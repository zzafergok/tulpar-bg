// Command cli runs migrations, seeding, admin bootstrap, and readiness checks.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/tulpar/tulpar-bg/db/migrations"
	"github.com/tulpar/tulpar-bg/internal/app"
	"github.com/tulpar/tulpar-bg/internal/config"
	"github.com/tulpar/tulpar-bg/internal/modules/user"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/platform/cache"
	"github.com/tulpar/tulpar-bg/internal/platform/database"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "tulpar-cli error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: cli <migrate|seed|create-admin|healthcheck>")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	switch args[0] {
	case "migrate":
		return runMigrate(ctx, args[1:])
	case "seed":
		return runSeed(ctx)
	case "create-admin":
		return runCreateAdmin(ctx, args[1:])
	case "healthcheck":
		return runHealthcheck(ctx)
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func loadDBConfig() (config.DB, error) {
	dbCfg, err := env.ParseAs[config.DB]()
	if err != nil {
		return config.DB{}, fmt.Errorf("parse db env: %w", err)
	}
	return dbCfg, nil
}

func runMigrate(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: cli migrate <up|down|status|create <name>>")
	}

	if args[0] == "create" {
		if len(args) < 2 {
			return errors.New("usage: cli migrate create <name>")
		}
		if err := goose.Create(nil, "db/migrations", args[1], "sql"); err != nil {
			return fmt.Errorf("create migration: %w", err)
		}
		return nil
	}

	dbCfg, err := loadDBConfig()
	if err != nil {
		return err
	}

	switch args[0] {
	case "up":
		pool, err := database.NewPool(ctx, dbCfg)
		if err != nil {
			return err
		}
		defer pool.Close()
		if err := app.RunMigrations(ctx, dbCfg.URL, pool); err != nil {
			return fmt.Errorf("run migrations: %w", err)
		}
		fmt.Println("migrations applied (goose + river)")
		return nil
	case "down":
		return withGoose(ctx, dbCfg.URL, func(ctx context.Context, db *sql.DB) error {
			return goose.DownContext(ctx, db, ".")
		})
	case "status":
		return withGoose(ctx, dbCfg.URL, func(ctx context.Context, db *sql.DB) error {
			return goose.StatusContext(ctx, db, ".")
		})
	default:
		return fmt.Errorf("unknown migrate action %q", args[0])
	}
}

func withGoose(ctx context.Context, dbURL string, fn func(context.Context, *sql.DB) error) error {
	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		return fmt.Errorf("open sql db: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := fn(ctx, sqlDB); err != nil {
		return fmt.Errorf("goose operation: %w", err)
	}
	return nil
}

func runSeed(ctx context.Context) error {
	dbCfg, err := loadDBConfig()
	if err != nil {
		return err
	}
	argonCfg, err := env.ParseAs[config.Argon2]()
	if err != nil {
		return fmt.Errorf("parse argon2 env: %w", err)
	}

	pool, err := database.NewPool(ctx, dbCfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	hasher := platformauth.NewPasswordHasher(argonCfg)
	repo := user.NewRepository(pool)

	seeds := []struct {
		email string
		name  string
		pass  string
		role  string
	}{
		{email: "admin@tulpar.dev", name: "Tulpar Admin", pass: "Password123!", role: user.RoleAdmin},
		{email: "user@tulpar.dev", name: "Tulpar Demo User", pass: "Password123!", role: user.RoleUser},
	}

	for _, s := range seeds {
		hash, err := hasher.Hash(s.pass)
		if err != nil {
			return fmt.Errorf("hash seed password: %w", err)
		}
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.New()
		}
		_, err = repo.Create(ctx, id, s.email, hash, s.name, s.role)
		if errors.Is(err, user.ErrEmailExists) {
			fmt.Printf("seed skipped (exists): %s\n", s.email)
			continue
		}
		if err != nil {
			return fmt.Errorf("seed %s: %w", s.email, err)
		}
		fmt.Printf("seed created: %s (%s)\n", s.email, s.role)
	}
	return nil
}

func runCreateAdmin(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	email := fs.String("email", "", "Admin email address")
	password := fs.String("password", "", "Admin password (min 8 chars)")
	name := fs.String("name", "Admin User", "Display name")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	if strings.TrimSpace(*email) == "" || len(*password) < 8 {
		return errors.New("--email and --password (min 8 chars) are required")
	}

	dbCfg, err := loadDBConfig()
	if err != nil {
		return err
	}
	argonCfg, err := env.ParseAs[config.Argon2]()
	if err != nil {
		return fmt.Errorf("parse argon2 env: %w", err)
	}

	pool, err := database.NewPool(ctx, dbCfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	hash, err := platformauth.NewPasswordHasher(argonCfg).Hash(*password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}

	u, err := user.NewRepository(pool).Create(ctx, id, *email, hash, *name, user.RoleAdmin)
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	fmt.Printf("created admin user %s (%s)\n", u.Email, u.ID)
	return nil
}

func runHealthcheck(ctx context.Context) error {
	dbCfg, err := loadDBConfig()
	if err != nil {
		return err
	}
	pool, err := database.NewPool(ctx, dbCfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	redisCfg, err := env.ParseAs[config.Redis]()
	if err != nil {
		return fmt.Errorf("parse redis env: %w", err)
	}
	if redisCfg.URL != "" {
		client, err := cache.NewClient(ctx, redisCfg.URL)
		if err != nil {
			return fmt.Errorf("connect redis: %w", err)
		}
		defer func() { _ = client.Close() }()
	}

	fmt.Println("healthcheck passed: postgres and redis reachable")
	return nil
}
