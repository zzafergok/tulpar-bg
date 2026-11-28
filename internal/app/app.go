// Package app wires application dependencies and runs HTTP/admin/worker servers.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers pgx driver for goose SQL migrations
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"github.com/riverqueue/river"

	"github.com/tulpar/tulpar-bg/db/migrations"
	"github.com/tulpar/tulpar-bg/internal/config"
	httpserver "github.com/tulpar/tulpar-bg/internal/http"
	"github.com/tulpar/tulpar-bg/internal/modules/audit"
	"github.com/tulpar/tulpar-bg/internal/modules/auth"
	"github.com/tulpar/tulpar-bg/internal/modules/user"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/platform/cache"
	"github.com/tulpar/tulpar-bg/internal/platform/database"
	"github.com/tulpar/tulpar-bg/internal/platform/logger"
	"github.com/tulpar/tulpar-bg/internal/platform/mail"
	"github.com/tulpar/tulpar-bg/internal/platform/queue"
	"github.com/tulpar/tulpar-bg/internal/platform/storage"
	"github.com/tulpar/tulpar-bg/internal/platform/telemetry"
	"github.com/tulpar/tulpar-bg/internal/shared/clock"
)

// App owns the application dependency graph and lifecycle resources.
type App struct {
	Config      config.Config
	Logger      *slog.Logger
	Pool        *pgxpool.Pool
	Redis       *redis.Client
	River       *queue.Client
	Storage     *storage.ObjectStore
	Router      http.Handler
	Tokens      *platformauth.TokenManager
	Hasher      *platformauth.PasswordHasher
	otelCleanup func(context.Context) error
}

type riverEnqueuer struct {
	client *queue.Client
}

func (e riverEnqueuer) Enqueue(ctx context.Context, args river.JobArgs) error {
	if err := queue.InsertTx(ctx, e.client, args, nil); err != nil {
		return fmt.Errorf("enqueue river job: %w", err)
	}
	return nil
}

type redisPinger struct {
	client *redis.Client
}

func (p redisPinger) Ping(ctx context.Context) error {
	if err := p.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis ping: %w", err)
	}
	return nil
}

// New initializes all infrastructure clients, repositories, services, workers, and HTTP router.
func New(ctx context.Context, cfg config.Config, withWorkers bool) (*App, error) {
	log := logger.New(cfg.Env, cfg.LogLevel)

	otelProvider, err := telemetry.Init(ctx, cfg.OTEL.ServiceName, cfg.OTEL.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("init telemetry: %w", err)
	}
	otelShutdown := otelProvider.Shutdown

	pool, err := database.NewPool(ctx, cfg.DB)
	if err != nil {
		_ = otelShutdown(ctx)
		return nil, err
	}

	if cfg.DB.AutoMigrate {
		if migErr := RunMigrations(ctx, cfg.DB.URL, pool); migErr != nil {
			pool.Close()
			_ = otelShutdown(ctx)
			return nil, migErr
		}
	}

	var redisClient *redis.Client
	var redisCheck httpserver.DependencyPinger
	if cfg.Redis.URL != "" {
		redisClient, err = cache.NewClient(ctx, cfg.Redis.URL)
		if err != nil {
			pool.Close()
			_ = otelShutdown(ctx)
			return nil, fmt.Errorf("init redis client: %w", err)
		}
		redisCheck = redisPinger{client: redisClient}
	}

	var mailer mail.Mailer = mail.NewLogMailer(log)
	if cfg.SMTP.Enabled {
		smtpMailer, smtpErr := mail.NewSMTPMailer(cfg.SMTP)
		if smtpErr != nil {
			if redisClient != nil {
				_ = redisClient.Close()
			}
			pool.Close()
			_ = otelShutdown(ctx)
			return nil, fmt.Errorf("init smtp mailer: %w", smtpErr)
		}
		mailer = smtpMailer
	}

	objStore, err := storage.NewObjectStore(ctx, cfg.S3)
	if err != nil {
		if redisClient != nil {
			_ = redisClient.Close()
		}
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, fmt.Errorf("init s3 store: %w", err)
	}

	var workers *river.Workers
	var periodic []*river.PeriodicJob
	if withWorkers {
		workers = river.NewWorkers()
		river.AddWorker(workers, auth.NewSendVerificationEmailWorker(mailer, log))
		river.AddWorker(workers, auth.NewSendPasswordResetEmailWorker(mailer, log))
		river.AddWorker(workers, audit.NewCleanupWorker(pool, log))

		periodic = []*river.PeriodicJob{
			river.NewPeriodicJob(
				river.PeriodicInterval(time.Hour),
				func() (river.JobArgs, *river.InsertOpts) {
					return audit.CleanupExpiredRecordsArgs{}, nil
				},
				&river.PeriodicJobOpts{RunOnStart: false},
			),
		}
	}

	riverClient, err := queue.NewClient(pool, workers, periodic, log)
	if err != nil {
		if redisClient != nil {
			_ = redisClient.Close()
		}
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, fmt.Errorf("init river client: %w", err)
	}

	sysClock := clock.SystemClock{}
	tokens := platformauth.NewTokenManager(cfg.JWT, sysClock.Now)
	hasher := platformauth.NewPasswordHasher(cfg.Argon2)
	txRunner := database.NewTxRunner(pool)

	auditRepo := audit.NewRepository(pool)
	auditSvc := audit.NewService(auditRepo, log, sysClock.Now)

	userRepo := user.NewRepository(pool)
	userSvc := user.NewService(userRepo, hasher, txRunner, auditSvc)
	userHandler := user.NewHandler(userSvc)

	authRepo := auth.NewRepository(pool)
	authSvc := auth.NewService(authRepo, hasher, tokens, riverEnqueuer{client: riverClient}, txRunner, auditSvc, sysClock.Now)
	authHandler := auth.NewHandler(authSvc)

	strictServer := httpserver.NewStrictServer(authHandler, userHandler)
	healthHandler := httpserver.NewHealthHandler(pool, redisCheck)

	router, err := httpserver.NewRouter(httpserver.RouterDeps{
		Config:           cfg,
		Logger:           log,
		Tokens:           tokens,
		Redis:            redisClient,
		Health:           healthHandler,
		StrictServer:     strictServer,
		IdempotencyStore: auditRepo,
		RateLimitPerMin:  120,
	})
	if err != nil {
		if redisClient != nil {
			_ = redisClient.Close()
		}
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, fmt.Errorf("init http router: %w", err)
	}

	return &App{
		Config:      cfg,
		Logger:      log,
		Pool:        pool,
		Redis:       redisClient,
		River:       riverClient,
		Storage:     objStore,
		Router:      router,
		Tokens:      tokens,
		Hasher:      hasher,
		otelCleanup: otelShutdown,
	}, nil
}

// RunMigrations applies application SQL migrations via goose and River queue migrations.
func RunMigrations(ctx context.Context, dbURL string, pool *pgxpool.Pool) error {
	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		return fmt.Errorf("open sql db for goose: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.UpContext(ctx, sqlDB, "."); err != nil {
		return fmt.Errorf("run goose migrations: %w", err)
	}
	if err := queue.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("run river migrations: %w", err)
	}
	return nil
}

// Close releases all infrastructure connections gracefully.
func (a *App) Close(ctx context.Context) error {
	var firstErr error
	if a.otelCleanup != nil {
		if err := a.otelCleanup(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if a.Redis != nil {
		if err := a.Redis.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if a.Pool != nil {
		a.Pool.Close()
	}
	return firstErr
}
