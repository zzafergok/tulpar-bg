package user

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/tulpar/tulpar-bg/internal/shared/errs"
	"github.com/tulpar/tulpar-bg/internal/shared/pagination"
)

// Store abstracts user persistence so Service remains unit-testable without Postgres.
type Store interface {
	GetByID(ctx context.Context, id uuid.UUID) (User, error)
	List(ctx context.Context, cursor pagination.Cursor) (ListResult, error)
	Create(ctx context.Context, id uuid.UUID, email, passwordHash, displayName, role string) (User, error)
	UpdateProfile(ctx context.Context, id uuid.UUID, displayName string) (User, error)
	SoftDelete(ctx context.Context, id uuid.UUID) error
}

// Hasher hashes raw passwords safely for admin-provisioned users.
type Hasher interface {
	Hash(password string) (string, error)
}

// AuditRecorder logs mutating user actions.
type AuditRecorder interface {
	Record(ctx context.Context, userID *uuid.UUID, action, entity, entityID string, metadata map[string]any) error
}

// TxRunner executes multi-step operations atomically inside a transaction.
type TxRunner interface {
	WithinTx(ctx context.Context, fn func(context.Context) error) error
}

// Service implements user management use cases.
type Service struct {
	store  Store
	hasher Hasher
	tx     TxRunner
	audit  AuditRecorder
}

// NewService creates a user Service.
func NewService(store Store, hasher Hasher, tx TxRunner, audit AuditRecorder) *Service {
	return &Service{
		store:  store,
		hasher: hasher,
		tx:     tx,
		audit:  audit,
	}
}

// GetMe returns the authenticated user's profile.
func (s *Service) GetMe(ctx context.Context, actorID uuid.UUID) (User, error) {
	u, err := s.store.GetByID(ctx, actorID)
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// UpdateMe updates the authenticated user's display name.
func (s *Service) UpdateMe(ctx context.Context, actorID uuid.UUID, displayName string) (User, error) {
	trimmed := strings.TrimSpace(displayName)
	if len(trimmed) < 2 || len(trimmed) > 50 {
		return User{}, errs.Validation("displayName must be between 2 and 50 characters", nil)
	}

	var updated User
	run := func(txCtx context.Context) error {
		u, err := s.store.UpdateProfile(txCtx, actorID, trimmed)
		if err != nil {
			return err
		}
		updated = u
		if s.audit != nil {
			if err := s.audit.Record(txCtx, &actorID, "user.profile_updated", "user", actorID.String(), map[string]any{
				"display_name": trimmed,
			}); err != nil {
				return fmt.Errorf("audit profile update: %w", err)
			}
		}
		return nil
	}

	if s.tx != nil {
		if err := s.tx.WithinTx(ctx, run); err != nil {
			return User{}, err
		}
		return updated, nil
	}
	if err := run(ctx); err != nil {
		return User{}, err
	}
	return updated, nil
}

// List returns cursor-paginated users (admin only).
func (s *Service) List(ctx context.Context, actorRole string, cursor pagination.Cursor) (ListResult, error) {
	if actorRole != RoleAdmin {
		return ListResult{}, ErrForbidden
	}
	return s.store.List(ctx, cursor)
}

// GetByID fetches any active user by ID (admin only unless targeting self).
func (s *Service) GetByID(ctx context.Context, actorID uuid.UUID, actorRole string, targetID uuid.UUID) (User, error) {
	if actorRole != RoleAdmin && actorID != targetID {
		return User{}, ErrForbidden
	}
	return s.store.GetByID(ctx, targetID)
}

// AdminCreate creates a new user with explicit role assignment (admin only).
func (s *Service) AdminCreate(ctx context.Context, actorID uuid.UUID, actorRole string, in CreateInput) (User, error) {
	if actorRole != RoleAdmin {
		return User{}, ErrForbidden
	}

	role := strings.TrimSpace(in.Role)
	if role == "" {
		role = RoleUser
	}
	if role != RoleUser && role != RoleAdmin {
		return User{}, errs.Validation("invalid role", nil)
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	newID, err := uuid.NewV7()
	if err != nil {
		newID = uuid.New()
	}

	var created User
	run := func(txCtx context.Context) error {
		u, createErr := s.store.Create(txCtx, newID, in.Email, hash, in.DisplayName, role)
		if createErr != nil {
			return createErr
		}
		created = u
		if s.audit != nil {
			if err := s.audit.Record(txCtx, &actorID, "user.admin_created", "user", u.ID.String(), map[string]any{
				"role": role,
			}); err != nil {
				return fmt.Errorf("audit admin create: %w", err)
			}
		}
		return nil
	}

	if s.tx != nil {
		if err := s.tx.WithinTx(ctx, run); err != nil {
			return User{}, err
		}
		return created, nil
	}
	if err := run(ctx); err != nil {
		return User{}, err
	}
	return created, nil
}

// Delete soft-deletes targetID (admin only).
func (s *Service) Delete(ctx context.Context, actorID uuid.UUID, actorRole string, targetID uuid.UUID) error {
	if actorRole != RoleAdmin {
		return ErrForbidden
	}
	run := func(txCtx context.Context) error {
		if err := s.store.SoftDelete(txCtx, targetID); err != nil {
			return err
		}
		if s.audit != nil {
			if err := s.audit.Record(txCtx, &actorID, "user.deleted", "user", targetID.String(), nil); err != nil {
				return fmt.Errorf("audit delete user: %w", err)
			}
		}
		return nil
	}
	if s.tx != nil {
		return s.tx.WithinTx(ctx, run)
	}
	return run(ctx)
}
