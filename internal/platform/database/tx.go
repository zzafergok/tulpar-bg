package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tulpar/tulpar-bg/internal/gen/db"
)

type txCtxKey struct{}

// DBTXFromContext returns the active transaction from ctx, or falls back to pool.
func DBTXFromContext(ctx context.Context, pool *pgxpool.Pool) db.DBTX {
	if tx, ok := ctx.Value(txCtxKey{}).(pgx.Tx); ok && tx != nil {
		return tx
	}
	return pool
}

// TxFromContext returns the active pgx.Tx in ctx if present.
func TxFromContext(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txCtxKey{}).(pgx.Tx)
	return tx, ok && tx != nil
}

// WithTx executes fn inside a database transaction stored on ctx.
// If ctx already carries a transaction, fn runs within that transaction without nesting a new begin/commit.
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(context.Context) error) error {
	if _, ok := TxFromContext(ctx); ok {
		return fn(ctx)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	txCtx := context.WithValue(ctx, txCtxKey{}, tx)
	if err := fn(txCtx); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return fmt.Errorf("%w (rollback failed: %w)", err, rbErr)
		}
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// TxRunner wraps a pgxpool.Pool to provide a clean service-layer transaction boundary.
type TxRunner struct {
	pool *pgxpool.Pool
}

// NewTxRunner builds a TxRunner around pool.
func NewTxRunner(pool *pgxpool.Pool) *TxRunner {
	return &TxRunner{pool: pool}
}

// WithinTx executes fn inside a transaction on the underlying pool.
func (r *TxRunner) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return WithTx(ctx, r.pool, fn)
}
