// Package queue manages PostgreSQL-backed River job queues and migrations.
package queue

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/tulpar/tulpar-bg/internal/platform/database"
)

// Client aliases the pgx-backed River client used for enqueuing and processing jobs.
type Client = river.Client[pgx.Tx]

// Migrate applies River internal queue schema migrations up to latest.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("create river migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("migrate river tables: %w", err)
	}
	return nil
}

// NewClient constructs a River client. Pass nil workers for enqueue-only API processes.
func NewClient(pool *pgxpool.Pool, workers *river.Workers, periodic []*river.PeriodicJob, log *slog.Logger) (*Client, error) {
	cfg := &river.Config{
		Logger: log,
	}
	if workers != nil {
		cfg.Queues = map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 20},
		}
		cfg.Workers = workers
	}
	if len(periodic) > 0 {
		cfg.PeriodicJobs = periodic
	}

	client, err := river.NewClient(riverpgxv5.New(pool), cfg)
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	return client, nil
}

// InsertTx enqueues a River job inside the context transaction when present,
// or falls back to a standalone insert when outside a transaction.
func InsertTx(ctx context.Context, client *Client, args river.JobArgs, opts *river.InsertOpts) error {
	if tx, ok := database.TxFromContext(ctx); ok {
		if _, err := client.InsertTx(ctx, tx, args, opts); err != nil {
			return fmt.Errorf("insert river job in tx (%s): %w", args.Kind(), err)
		}
		return nil
	}
	if _, err := client.Insert(ctx, args, opts); err != nil {
		return fmt.Errorf("insert river job (%s): %w", args.Kind(), err)
	}
	return nil
}
