package user

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tulpar/tulpar-bg/internal/gen/db"
	"github.com/tulpar/tulpar-bg/internal/platform/database"
	"github.com/tulpar/tulpar-bg/internal/shared/pagination"
)

// Repository handles PostgreSQL persistence for users via sqlc.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs a PostgreSQL user repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// GetByID fetches an active user by primary key.
func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (User, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.GetUserByID(ctx, id)
	if err != nil {
		if database.IsNotFound(err) {
			return User{}, ErrUserNotFound
		}
		return User{}, fmt.Errorf("get user by id: %w", err)
	}
	return User{
		ID:            row.ID,
		Email:         row.Email,
		PasswordHash:  row.PasswordHash,
		DisplayName:   row.DisplayName,
		Role:          row.Role,
		EmailVerified: row.EmailVerified,
		CreatedAt:     row.CreatedAt.Time,
		UpdatedAt:     row.UpdatedAt.Time,
	}, nil
}

// List returns cursor-paginated users ordered descending by ID.
func (r *Repository) List(ctx context.Context, cursor pagination.Cursor) (ListResult, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))

	var afterPG uuid.NullUUID
	if cursor.AfterID != nil && *cursor.AfterID != uuid.Nil {
		afterPG = uuid.NullUUID{UUID: *cursor.AfterID, Valid: true}
	}

	fetchLimit := int32(cursor.Limit + 1) //nolint:gosec // bounded <=101 by pagination.Clamp
	rows, err := q.ListUsers(ctx, db.ListUsersParams{
		Limit:   fetchLimit,
		AfterID: afterPG,
	})
	if err != nil {
		return ListResult{}, fmt.Errorf("list users: %w", err)
	}

	hasMore := len(rows) > cursor.Limit
	if hasMore {
		rows = rows[:cursor.Limit]
	}

	items := make([]User, 0, len(rows))
	for _, row := range rows {
		items = append(items, User{
			ID:            row.ID,
			Email:         row.Email,
			PasswordHash:  row.PasswordHash,
			DisplayName:   row.DisplayName,
			Role:          row.Role,
			EmailVerified: row.EmailVerified,
			CreatedAt:     row.CreatedAt.Time,
			UpdatedAt:     row.UpdatedAt.Time,
		})
	}

	var nextCursor *uuid.UUID
	if hasMore && len(items) > 0 {
		last := items[len(items)-1].ID
		nextCursor = &last
	}

	return ListResult{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// Create inserts a new user row and maps unique email constraint violations.
func (r *Repository) Create(ctx context.Context, id uuid.UUID, email, passwordHash, displayName, role string) (User, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.CreateUser(ctx, db.CreateUserParams{
		ID:           id,
		Email:        strings.ToLower(strings.TrimSpace(email)),
		PasswordHash: passwordHash,
		DisplayName:  strings.TrimSpace(displayName),
		Role:         role,
	})
	if err != nil {
		if database.IsUniqueViolation(err) {
			return User{}, ErrEmailExists
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return User{
		ID:            row.ID,
		Email:         row.Email,
		PasswordHash:  row.PasswordHash,
		DisplayName:   row.DisplayName,
		Role:          row.Role,
		EmailVerified: row.EmailVerified,
		CreatedAt:     row.CreatedAt.Time,
		UpdatedAt:     row.UpdatedAt.Time,
	}, nil
}

// UpdateProfile updates an active user's display name.
func (r *Repository) UpdateProfile(ctx context.Context, id uuid.UUID, displayName string) (User, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.UpdateUserProfile(ctx, db.UpdateUserProfileParams{
		ID:          id,
		DisplayName: strings.TrimSpace(displayName),
	})
	if err != nil {
		if database.IsNotFound(err) {
			return User{}, ErrUserNotFound
		}
		return User{}, fmt.Errorf("update user profile: %w", err)
	}
	return User{
		ID:            row.ID,
		Email:         row.Email,
		PasswordHash:  row.PasswordHash,
		DisplayName:   row.DisplayName,
		Role:          row.Role,
		EmailVerified: row.EmailVerified,
		CreatedAt:     row.CreatedAt.Time,
		UpdatedAt:     row.UpdatedAt.Time,
	}, nil
}

// SoftDelete marks a user deleted without destroying audit history.
func (r *Repository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	affected, err := q.SoftDeleteUser(ctx, id)
	if err != nil {
		return fmt.Errorf("soft delete user: %w", err)
	}
	if affected == 0 {
		return ErrUserNotFound
	}
	return nil
}
