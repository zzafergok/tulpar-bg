package audit

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Store defines persistence operations required by audit Service.
type Store interface {
	CreateAuditLog(ctx context.Context, entry Entry) error
	ListByUser(ctx context.Context, userID uuid.UUID, limit int32) ([]Entry, error)
}

// Service records security and lifecycle audit entries.
type Service struct {
	store Store
	log   *slog.Logger
	nowFn func() time.Time
}

// NewService constructs an audit Service.
func NewService(store Store, log *slog.Logger, nowFn func() time.Time) *Service {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Service{store: store, log: log, nowFn: nowFn}
}

// Record stores an audit event synchronously (typically inside the caller's DB transaction).
func (s *Service) Record(ctx context.Context, userID *uuid.UUID, action, entity, entityID string, metadata map[string]any) error {
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	if err := s.store.CreateAuditLog(ctx, Entry{
		ID:        id,
		UserID:    userID,
		Action:    action,
		Entity:    entity,
		EntityID:  entityID,
		Metadata:  metadata,
		CreatedAt: s.nowFn(),
	}); err != nil {
		return fmt.Errorf("record audit event %s: %w", action, err)
	}
	return nil
}

// ListForUser lists recent audit log entries for userID.
func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID, limit int32) ([]Entry, error) {
	items, err := s.store.ListByUser(ctx, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list user audit logs: %w", err)
	}
	return items, nil
}
