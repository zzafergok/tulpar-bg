package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tulpar/tulpar-bg/internal/gen/db"
	"github.com/tulpar/tulpar-bg/internal/http/middleware"
	"github.com/tulpar/tulpar-bg/internal/platform/database"
)

// Repository persists audit events and idempotency keys using sqlc queries.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository builds a Postgres-backed audit & idempotency repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// CreateAuditLog inserts an audit log row (respecting context transactions if present).
func (r *Repository) CreateAuditLog(ctx context.Context, entry Entry) error {
	metaBytes, err := json.Marshal(entry.Metadata)
	if err != nil {
		return fmt.Errorf("marshal audit metadata: %w", err)
	}
	if len(entry.Metadata) == 0 {
		metaBytes = []byte("{}")
	}

	var userPG uuid.NullUUID
	if entry.UserID != nil && *entry.UserID != uuid.Nil {
		userPG = uuid.NullUUID{UUID: *entry.UserID, Valid: true}
	}

	q := db.New(database.DBTXFromContext(ctx, r.pool))
	if err := q.CreateAuditLog(ctx, db.CreateAuditLogParams{
		ID:           entry.ID,
		UserID:       userPG,
		Action:       entry.Action,
		Entity:       entry.Entity,
		EntityID:     entry.EntityID,
		MetadataJson: string(metaBytes),
	}); err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

// ListByUser returns recent audit events authored for userID.
func (r *Repository) ListByUser(ctx context.Context, userID uuid.UUID, limit int32) ([]Entry, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	rows, err := q.ListAuditLogsForUser(ctx, db.ListAuditLogsForUserParams{
		UserID: uuid.NullUUID{UUID: userID, Valid: true},
		Limit:  limit,
	})
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}

	out := make([]Entry, 0, len(rows))
	for _, row := range rows {
		var uid *uuid.UUID
		if row.UserID.Valid {
			u := row.UserID.UUID
			uid = &u
		}
		var meta map[string]any
		if row.MetadataJson != "" {
			_ = json.Unmarshal([]byte(row.MetadataJson), &meta)
		}
		out = append(out, Entry{
			ID:        row.ID,
			UserID:    uid,
			Action:    row.Action,
			Entity:    row.Entity,
			EntityID:  row.EntityID,
			Metadata:  meta,
			CreatedAt: row.CreatedAt.Time,
		})
	}
	return out, nil
}

// GetIdempotencyRecord retrieves an unexpired cached HTTP response for key.
func (r *Repository) GetIdempotencyRecord(ctx context.Context, key string) (middleware.IdempotencyRecord, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.GetIdempotencyKey(ctx, key)
	if err != nil {
		if database.IsNotFound(err) {
			return middleware.IdempotencyRecord{}, middleware.ErrIdempotencyNotFound
		}
		return middleware.IdempotencyRecord{}, fmt.Errorf("get idempotency key: %w", err)
	}
	return middleware.IdempotencyRecord{
		Key:         row.Key,
		RequestHash: row.RequestHash,
		StatusCode:  int(row.StatusCode),
		BodyJSON:    row.BodyJson,
		ExpiresAt:   row.ExpiresAt.Time,
	}, nil
}

// PutIdempotencyRecord stores an HTTP response keyed by Idempotency-Key.
func (r *Repository) PutIdempotencyRecord(ctx context.Context, rec middleware.IdempotencyRecord) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	if err := q.PutIdempotencyKey(ctx, db.PutIdempotencyKeyParams{
		Key:         rec.Key,
		RequestHash: rec.RequestHash,
		StatusCode:  int32(rec.StatusCode), //nolint:gosec // HTTP status code fits int32
		BodyJson:    rec.BodyJSON,
		ExpiresAt:   pgtype.Timestamptz{Time: rec.ExpiresAt, Valid: true},
	}); err != nil {
		return fmt.Errorf("put idempotency key: %w", err)
	}
	return nil
}
