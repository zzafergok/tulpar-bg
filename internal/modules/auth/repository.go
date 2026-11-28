package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tulpar/tulpar-bg/internal/gen/db"
	"github.com/tulpar/tulpar-bg/internal/platform/database"
)

// Repository manages PostgreSQL persistence for auth credentials and refresh sessions.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs a PostgreSQL auth repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// CreateUser inserts a new user account.
func (r *Repository) CreateUser(ctx context.Context, id uuid.UUID, email, passwordHash, displayName, role string) (User, error) {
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
			return User{}, ErrEmailAlreadyExists
		}
		return User{}, fmt.Errorf("create auth user: %w", err)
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

// GetUserByEmail fetches an active user by lowercase email.
func (r *Repository) GetUserByEmail(ctx context.Context, email string) (User, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if database.IsNotFound(err) {
			return User{}, ErrUserNotFound
		}
		return User{}, fmt.Errorf("get auth user by email: %w", err)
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

// GetUserByID fetches an active user by ID.
func (r *Repository) GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.GetUserByID(ctx, id)
	if err != nil {
		if database.IsNotFound(err) {
			return User{}, ErrUserNotFound
		}
		return User{}, fmt.Errorf("get auth user by id: %w", err)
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

// UpdateUserPassword replaces userID's Argon2id password hash.
func (r *Repository) UpdateUserPassword(ctx context.Context, userID uuid.UUID, passwordHash string) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	affected, err := q.UpdateUserPassword(ctx, db.UpdateUserPasswordParams{
		ID:           userID,
		PasswordHash: passwordHash,
	})
	if err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	if affected == 0 {
		return ErrUserNotFound
	}
	return nil
}

// MarkEmailVerified sets email_verified = true for userID.
func (r *Repository) MarkEmailVerified(ctx context.Context, userID uuid.UUID) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	affected, err := q.MarkUserEmailVerified(ctx, userID)
	if err != nil {
		return fmt.Errorf("mark email verified: %w", err)
	}
	if affected == 0 {
		return ErrUserNotFound
	}
	return nil
}

// CreateSession inserts a refresh session row.
func (r *Repository) CreateSession(ctx context.Context, sess Session) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	var ua pgtype.Text
	if sess.UserAgent != "" {
		ua = pgtype.Text{String: sess.UserAgent, Valid: true}
	}
	_, err := q.CreateSession(ctx, db.CreateSessionParams{
		ID:               sess.ID,
		UserID:           sess.UserID,
		FamilyID:         sess.FamilyID,
		RefreshTokenHash: sess.RefreshTokenHash,
		UserAgent:        ua,
		ExpiresAt:        pgtype.Timestamptz{Time: sess.ExpiresAt, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// GetSessionByTokenHash retrieves a session by its SHA-256 refresh token digest.
func (r *Repository) GetSessionByTokenHash(ctx context.Context, hash string) (Session, error) {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	row, err := q.GetSessionByTokenHash(ctx, hash)
	if err != nil {
		if database.IsNotFound(err) {
			return Session{}, ErrInvalidRefreshToken
		}
		return Session{}, fmt.Errorf("get session by token hash: %w", err)
	}

	var revokedAt *time.Time
	if row.RevokedAt.Valid {
		t := row.RevokedAt.Time
		revokedAt = &t
	}
	return Session{
		ID:               row.ID,
		UserID:           row.UserID,
		FamilyID:         row.FamilyID,
		RefreshTokenHash: row.RefreshTokenHash,
		UserAgent:        row.UserAgent.String,
		ExpiresAt:        row.ExpiresAt.Time,
		RevokedAt:        revokedAt,
		CreatedAt:        row.CreatedAt.Time,
	}, nil
}

// RevokeSessionByID revokes a single refresh session.
func (r *Repository) RevokeSessionByID(ctx context.Context, id uuid.UUID) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	if err := q.RevokeSessionByID(ctx, id); err != nil {
		return fmt.Errorf("revoke session by id: %w", err)
	}
	return nil
}

// RevokeSessionFamily revokes all sessions sharing familyID after reuse detection.
func (r *Repository) RevokeSessionFamily(ctx context.Context, familyID uuid.UUID) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	if err := q.RevokeSessionFamily(ctx, familyID); err != nil {
		return fmt.Errorf("revoke session family: %w", err)
	}
	return nil
}

// RevokeAllUserSessions revokes every active refresh session belonging to userID.
func (r *Repository) RevokeAllUserSessions(ctx context.Context, userID uuid.UUID) error {
	q := db.New(database.DBTXFromContext(ctx, r.pool))
	if err := q.RevokeAllUserSessions(ctx, userID); err != nil {
		return fmt.Errorf("revoke all user sessions: %w", err)
	}
	return nil
}
