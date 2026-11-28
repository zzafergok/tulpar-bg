// Package audit records security events, idempotency cache rows, and periodic cleanup jobs.
package audit

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// CleanupExpiredRecordsArgs schedules periodic removal of expired sessions and idempotency keys.
type CleanupExpiredRecordsArgs struct{}

// Kind identifies the cleanup job in River.
func (CleanupExpiredRecordsArgs) Kind() string {
	return "audit.cleanup_expired_records"
}

// CleanupWorker prunes expired sessions and idempotency cache rows safely in background batches.
type CleanupWorker struct {
	river.WorkerDefaults[CleanupExpiredRecordsArgs]
	pool *pgxpool.Pool
	log  *slog.Logger
}

// NewCleanupWorker builds a River worker for periodic expired record pruning.
func NewCleanupWorker(pool *pgxpool.Pool, log *slog.Logger) *CleanupWorker {
	return &CleanupWorker{pool: pool, log: log}
}

// Work deletes expired sessions and idempotency keys from PostgreSQL.
func (w *CleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupExpiredRecordsArgs]) error {
	res1, err := w.pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE expires_at < NOW()`)
	if err != nil {
		return fmt.Errorf("prune idempotency keys: %w", err)
	}
	res2, err := w.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < NOW() - INTERVAL '7 days'`)
	if err != nil {
		return fmt.Errorf("prune expired sessions: %w", err)
	}

	w.log.InfoContext(ctx, "periodic expired record cleanup completed",
		slog.Int64("idempotency_deleted", res1.RowsAffected()),
		slog.Int64("sessions_deleted", res2.RowsAffected()),
	)
	return nil
}
