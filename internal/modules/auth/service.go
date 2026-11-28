package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
)

// Store defines auth database operations consumed by Service.
type Store interface {
	CreateUser(ctx context.Context, id uuid.UUID, email, passwordHash, displayName, role string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (User, error)
	UpdateUserPassword(ctx context.Context, userID uuid.UUID, passwordHash string) error
	MarkEmailVerified(ctx context.Context, userID uuid.UUID) error
	CreateSession(ctx context.Context, sess Session) error
	GetSessionByTokenHash(ctx context.Context, hash string) (Session, error)
	RevokeSessionByID(ctx context.Context, id uuid.UUID) error
	RevokeSessionFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeAllUserSessions(ctx context.Context, userID uuid.UUID) error
}

// PasswordHasher abstracts password hashing, verification, timing equalization, and rehashing.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encodedHash string) (bool, error)
	DummyVerify(password string)
	NeedsRehash(encodedHash string) bool
}

// TokenIssuer abstracts access JWT, opaque refresh tokens, and short-lived action tokens.
type TokenIssuer interface {
	SignAccessToken(userID, sessionID uuid.UUID, role string) (string, error)
	GenerateOpaqueToken() (raw string, hash string, err error)
	HashToken(raw string) string
	SignActionToken(userID uuid.UUID, purpose string, ttl time.Duration) (string, error)
	VerifyActionToken(raw, expectedPurpose string) (uuid.UUID, error)
	AccessTTL() time.Duration
	RefreshTTL() time.Duration
}

// JobEnqueuer schedules background River jobs (transactional when ctx carries a tx).
type JobEnqueuer interface {
	Enqueue(ctx context.Context, args river.JobArgs) error
}

// TxRunner runs operations atomically in a transaction.
type TxRunner interface {
	WithinTx(ctx context.Context, fn func(context.Context) error) error
}

// AuditRecorder persists security audit events.
type AuditRecorder interface {
	Record(ctx context.Context, userID *uuid.UUID, action, entity, entityID string, metadata map[string]any) error
}

// Service implements authentication, session rotation, and account recovery use cases.
type Service struct {
	store  Store
	hasher PasswordHasher
	tokens TokenIssuer
	jobs   JobEnqueuer
	tx     TxRunner
	audit  AuditRecorder
	nowFn  func() time.Time
}

// NewService constructs an auth Service.
func NewService(
	store Store,
	hasher PasswordHasher,
	tokens TokenIssuer,
	jobs JobEnqueuer,
	tx TxRunner,
	audit AuditRecorder,
	nowFn func() time.Time,
) *Service {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		store:  store,
		hasher: hasher,
		tokens: tokens,
		jobs:   jobs,
		tx:     tx,
		audit:  audit,
		nowFn:  nowFn,
	}
}

func (s *Service) runTx(ctx context.Context, fn func(context.Context) error) error {
	if s.tx != nil {
		return s.tx.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func newUUID() uuid.UUID {
	if id, err := uuid.NewV7(); err == nil {
		return id
	}
	return uuid.New()
}

func (s *Service) recordAudit(ctx context.Context, userID *uuid.UUID, action, entity, entityID string) error {
	if s.audit == nil {
		return nil
	}
	if err := s.audit.Record(ctx, userID, action, entity, entityID, nil); err != nil {
		return fmt.Errorf("record audit %s: %w", action, err)
	}
	return nil
}

// Register creates a new user account, opens an initial session, and enqueues verification email.
func (s *Service) Register(ctx context.Context, in RegisterInput) (Result, error) {
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}

	userID := newUUID()
	var result Result

	err = s.runTx(ctx, func(txCtx context.Context) error {
		u, createErr := s.store.CreateUser(txCtx, userID, in.Email, hash, in.DisplayName, DefaultRole)
		if createErr != nil {
			return createErr
		}

		tokens, sessErr := s.issueSession(txCtx, u, newUUID(), in.UserAgent)
		if sessErr != nil {
			return sessErr
		}

		if s.jobs != nil {
			verifyToken, tokErr := s.tokens.SignActionToken(u.ID, platformauth.PurposeVerifyEmail, 24*time.Hour)
			if tokErr != nil {
				return fmt.Errorf("sign verification token: %w", tokErr)
			}
			if enqErr := s.jobs.Enqueue(txCtx, SendVerificationEmailArgs{
				UserID: u.ID,
				Email:  u.Email,
				Token:  verifyToken,
			}); enqErr != nil {
				return fmt.Errorf("enqueue verification email: %w", enqErr)
			}
		}

		if audErr := s.recordAudit(txCtx, &u.ID, "auth.registered", "user", u.ID.String()); audErr != nil {
			return audErr
		}

		result = Result{User: u, Tokens: tokens}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// Login authenticates email/password, transparently rehashes outdated Argon2id hashes, and issues tokens.
func (s *Service) Login(ctx context.Context, in LoginInput) (Result, error) {
	u, err := s.store.GetUserByEmail(ctx, in.Email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			s.hasher.DummyVerify(in.Password)
			_ = s.recordAudit(ctx, nil, "auth.login_failed", "auth", strings.ToLower(strings.TrimSpace(in.Email)))
			return Result{}, ErrInvalidCredentials
		}
		return Result{}, err
	}

	ok, verifyErr := s.hasher.Verify(in.Password, u.PasswordHash)
	if verifyErr != nil || !ok {
		_ = s.recordAudit(ctx, &u.ID, "auth.login_failed", "user", u.ID.String())
		return Result{}, ErrInvalidCredentials
	}

	var result Result
	err = s.runTx(ctx, func(txCtx context.Context) error {
		if s.hasher.NeedsRehash(u.PasswordHash) {
			if newHash, hashErr := s.hasher.Hash(in.Password); hashErr == nil {
				if updErr := s.store.UpdateUserPassword(txCtx, u.ID, newHash); updErr != nil {
					return updErr
				}
			}
		}

		tokens, sessErr := s.issueSession(txCtx, u, newUUID(), in.UserAgent)
		if sessErr != nil {
			return sessErr
		}

		if audErr := s.recordAudit(txCtx, &u.ID, "auth.logged_in", "user", u.ID.String()); audErr != nil {
			return audErr
		}

		result = Result{User: u, Tokens: tokens}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// Refresh rotates a refresh token once and revokes the whole family on token reuse.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken, userAgent string) (Result, error) {
	tokenHash := s.tokens.HashToken(rawRefreshToken)

	var reusedFamily *uuid.UUID
	var reusedUser *uuid.UUID
	var result Result

	err := s.runTx(ctx, func(txCtx context.Context) error {
		sess, err := s.store.GetSessionByTokenHash(txCtx, tokenHash)
		if err != nil {
			return err
		}
		if !platformauth.CompareTokenHash(sess.RefreshTokenHash, tokenHash) {
			return ErrInvalidRefreshToken
		}
		if sess.RevokedAt != nil {
			fid := sess.FamilyID
			uid := sess.UserID
			reusedFamily = &fid
			reusedUser = &uid
			return ErrRefreshTokenReused
		}
		if !sess.ExpiresAt.After(s.nowFn()) {
			return ErrInvalidRefreshToken
		}

		if revokeErr := s.store.RevokeSessionByID(txCtx, sess.ID); revokeErr != nil {
			return revokeErr
		}

		u, userErr := s.store.GetUserByID(txCtx, sess.UserID)
		if userErr != nil {
			return ErrInvalidRefreshToken
		}

		tokens, sessErr := s.issueSession(txCtx, u, sess.FamilyID, userAgent)
		if sessErr != nil {
			return sessErr
		}

		if audErr := s.recordAudit(txCtx, &u.ID, "auth.token_refreshed", "session", sess.FamilyID.String()); audErr != nil {
			return audErr
		}

		result = Result{User: u, Tokens: tokens}
		return nil
	})
	if reusedFamily != nil {
		// Execute family revocation outside the aborted transaction so it commits reliably.
		_ = s.store.RevokeSessionFamily(ctx, *reusedFamily)
		_ = s.recordAudit(ctx, reusedUser, "auth.refresh_token_reused", "session", reusedFamily.String())
	}
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// Logout revokes the session associated with rawRefreshToken.
func (s *Service) Logout(ctx context.Context, rawRefreshToken string) error {
	tokenHash := s.tokens.HashToken(rawRefreshToken)
	sess, err := s.store.GetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrInvalidRefreshToken) {
			return nil
		}
		return err
	}
	return s.runTx(ctx, func(txCtx context.Context) error {
		if revokeErr := s.store.RevokeSessionByID(txCtx, sess.ID); revokeErr != nil {
			return revokeErr
		}
		return s.recordAudit(txCtx, &sess.UserID, "auth.logged_out", "session", sess.ID.String())
	})
}

// LogoutAll revokes every active refresh session for userID.
func (s *Service) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return s.runTx(ctx, func(txCtx context.Context) error {
		if err := s.store.RevokeAllUserSessions(txCtx, userID); err != nil {
			return err
		}
		return s.recordAudit(txCtx, &userID, "auth.logged_out_all", "user", userID.String())
	})
}

// VerifyEmail validates an email-verification action token and marks the account verified.
func (s *Service) VerifyEmail(ctx context.Context, rawToken string) error {
	userID, err := s.tokens.VerifyActionToken(rawToken, platformauth.PurposeVerifyEmail)
	if err != nil {
		return ErrInvalidActionToken
	}
	return s.runTx(ctx, func(txCtx context.Context) error {
		if markErr := s.store.MarkEmailVerified(txCtx, userID); markErr != nil {
			return markErr
		}
		return s.recordAudit(txCtx, &userID, "auth.email_verified", "user", userID.String())
	})
}

// ForgotPassword triggers an asynchronous password-reset email without disclosing account existence.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil
		}
		return err
	}
	if s.jobs == nil {
		return nil
	}
	token, err := s.tokens.SignActionToken(u.ID, platformauth.PurposeResetPassword, time.Hour)
	if err != nil {
		return fmt.Errorf("sign reset token: %w", err)
	}
	if err := s.jobs.Enqueue(ctx, SendPasswordResetEmailArgs{
		UserID: u.ID,
		Email:  u.Email,
		Token:  token,
	}); err != nil {
		return fmt.Errorf("enqueue password reset email: %w", err)
	}
	return nil
}

// ResetPassword validates a reset token, sets a new Argon2id hash, and revokes all sessions.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	userID, err := s.tokens.VerifyActionToken(rawToken, platformauth.PurposeResetPassword)
	if err != nil {
		return ErrInvalidActionToken
	}

	hash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	return s.runTx(ctx, func(txCtx context.Context) error {
		if updErr := s.store.UpdateUserPassword(txCtx, userID, hash); updErr != nil {
			return updErr
		}
		if revErr := s.store.RevokeAllUserSessions(txCtx, userID); revErr != nil {
			return revErr
		}
		return s.recordAudit(txCtx, &userID, "auth.password_reset", "user", userID.String())
	})
}

func (s *Service) issueSession(ctx context.Context, u User, familyID uuid.UUID, userAgent string) (Tokens, error) {
	sessionID := newUUID()
	rawRefresh, refreshHash, err := s.tokens.GenerateOpaqueToken()
	if err != nil {
		return Tokens{}, fmt.Errorf("generate refresh token: %w", err)
	}
	now := s.nowFn()
	if err := s.store.CreateSession(ctx, Session{
		ID:               sessionID,
		UserID:           u.ID,
		FamilyID:         familyID,
		RefreshTokenHash: refreshHash,
		UserAgent:        userAgent,
		ExpiresAt:        now.Add(s.tokens.RefreshTTL()),
		CreatedAt:        now,
	}); err != nil {
		return Tokens{}, err
	}

	accessToken, err := s.tokens.SignAccessToken(u.ID, sessionID, u.Role)
	if err != nil {
		return Tokens{}, fmt.Errorf("sign access token: %w", err)
	}

	return Tokens{
		AccessToken:   accessToken,
		RefreshToken:  rawRefresh,
		ExpiresInSecs: int64(s.tokens.AccessTTL().Seconds()),
	}, nil
}
