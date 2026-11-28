// Package testutil provides fast deterministic test configuration and Postgres helpers.
package testutil

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/app"
	"github.com/tulpar/tulpar-bg/internal/config"
	"github.com/tulpar/tulpar-bg/internal/platform/database"
)

var migrateOnce sync.Once

// NewDiscardLogger returns a structured logger that discards output for clean test logs.
func NewDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// FastTestConfig builds a valid config optimized for rapid tests.
func FastTestConfig(dbURL, redisURL string) config.Config {
	return config.Config{
		Env:      "test",
		LogLevel: slog.LevelError,
		HTTP: config.HTTP{
			Addr:            ":0",
			AdminAddr:       ":0",
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    5 * time.Second,
			ShutdownTimeout: 5 * time.Second,
			CORSOrigins:     []string{"*"},
			MaxBodyBytes:    1048576,
		},
		DB: config.DB{
			URL:              dbURL,
			MaxConns:         5,
			MinConns:         1,
			ConnMaxLifetime:  5 * time.Minute,
			ConnMaxIdleTime:  1 * time.Minute,
			StatementTimeout: 5 * time.Second,
		},
		Redis: config.Redis{
			URL: redisURL,
		},
		JWT: config.JWT{
			AccessSecret:  "test-access-secret-minimum-32-characters!!",
			RefreshSecret: "test-refresh-secret-minimum-32-characters!",
			AccessTTL:     15 * time.Minute,
			RefreshTTL:    24 * time.Hour,
			Issuer:        "tulpar-bg-test",
		},
		Argon2: config.Argon2{
			MemoryKB:    4096,
			Iterations:  1,
			Parallelism: 1,
		},
	}
}

// OpenTestPool connects to DB_URL and runs migrations once; skips when DB_URL is unset.
func OpenTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		t.Skip("DB_URL not configured; skipping postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg := FastTestConfig(dbURL, "")
	pool, err := database.NewPool(ctx, cfg.DB)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	var migErr error
	migrateOnce.Do(func() {
		migErr = app.RunMigrations(ctx, dbURL, pool)
	})
	require.NoError(t, migErr)

	return pool
}
