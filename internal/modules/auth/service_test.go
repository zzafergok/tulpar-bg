package auth_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/tulpar/tulpar-bg/internal/config"
	"github.com/tulpar/tulpar-bg/internal/modules/auth"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type fakeStore struct {
	users    map[uuid.UUID]auth.User
	byEmail  map[string]uuid.UUID
	sessions map[string]auth.Session
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:    make(map[uuid.UUID]auth.User),
		byEmail:  make(map[string]uuid.UUID),
		sessions: make(map[string]auth.Session),
	}
}

func (s *fakeStore) CreateUser(_ context.Context, id uuid.UUID, email, hash, displayName, role string) (auth.User, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if _, exists := s.byEmail[norm]; exists {
		return auth.User{}, auth.ErrEmailAlreadyExists
	}
	now := time.Now().UTC()
	u := auth.User{
		ID:           id,
		Email:        norm,
		PasswordHash: hash,
		DisplayName:  displayName,
		Role:         role,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.users[id] = u
	s.byEmail[norm] = id
	return u, nil
}

func (s *fakeStore) GetUserByEmail(_ context.Context, email string) (auth.User, error) {
	id, ok := s.byEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return auth.User{}, auth.ErrUserNotFound
	}
	return s.users[id], nil
}

func (s *fakeStore) GetUserByID(_ context.Context, id uuid.UUID) (auth.User, error) {
	u, ok := s.users[id]
	if !ok {
		return auth.User{}, auth.ErrUserNotFound
	}
	return u, nil
}

func (s *fakeStore) UpdateUserPassword(_ context.Context, id uuid.UUID, newHash string) error {
	u, ok := s.users[id]
	if !ok {
		return auth.ErrUserNotFound
	}
	u.PasswordHash = newHash
	s.users[id] = u
	return nil
}

func (s *fakeStore) MarkEmailVerified(_ context.Context, id uuid.UUID) error {
	u, ok := s.users[id]
	if !ok {
		return auth.ErrUserNotFound
	}
	u.EmailVerified = true
	s.users[id] = u
	return nil
}

func (s *fakeStore) CreateSession(_ context.Context, sess auth.Session) error {
	s.sessions[sess.RefreshTokenHash] = sess
	return nil
}

func (s *fakeStore) GetSessionByTokenHash(_ context.Context, hash string) (auth.Session, error) {
	sess, ok := s.sessions[hash]
	if !ok {
		return auth.Session{}, auth.ErrInvalidRefreshToken
	}
	return sess, nil
}

func (s *fakeStore) RevokeSessionByID(_ context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	for k, sess := range s.sessions {
		if sess.ID == id {
			sess.RevokedAt = &now
			s.sessions[k] = sess
		}
	}
	return nil
}

func (s *fakeStore) RevokeSessionFamily(_ context.Context, familyID uuid.UUID) error {
	now := time.Now().UTC()
	for k, sess := range s.sessions {
		if sess.FamilyID == familyID {
			sess.RevokedAt = &now
			s.sessions[k] = sess
		}
	}
	return nil
}

func (s *fakeStore) RevokeAllUserSessions(_ context.Context, userID uuid.UUID) error {
	now := time.Now().UTC()
	for k, sess := range s.sessions {
		if sess.UserID == userID {
			sess.RevokedAt = &now
			s.sessions[k] = sess
		}
	}
	return nil
}

type fakeJobs struct {
	enqueued []river.JobArgs
}

func (j *fakeJobs) Enqueue(_ context.Context, args river.JobArgs) error {
	j.enqueued = append(j.enqueued, args)
	return nil
}

type fakeAudit struct {
	actions []string
}

func (a *fakeAudit) Record(_ context.Context, _ *uuid.UUID, action, _, _ string, _ map[string]any) error {
	a.actions = append(a.actions, action)
	return nil
}

type spyHasher struct {
	inner       *platformauth.PasswordHasher
	dummyCalled int
}

func (h *spyHasher) Hash(p string) (string, error)      { return h.inner.Hash(p) }
func (h *spyHasher) Verify(p, enc string) (bool, error) { return h.inner.Verify(p, enc) }
func (h *spyHasher) NeedsRehash(enc string) bool        { return h.inner.NeedsRehash(enc) }
func (h *spyHasher) DummyVerify(p string)               { h.dummyCalled++; h.inner.DummyVerify(p) }

func newTestAuthService(now *time.Time, hasherCost config.Argon2) (*auth.Service, *fakeStore, *fakeJobs, *fakeAudit, *spyHasher) {
	store := newFakeStore()
	jobs := &fakeJobs{}
	aud := &fakeAudit{}
	hasher := &spyHasher{inner: platformauth.NewPasswordHasher(hasherCost)}
	tokens := platformauth.NewTokenManager(config.JWT{
		AccessSecret:  "test-access-secret-minimum-32-characters!!",
		RefreshSecret: "test-refresh-secret-minimum-32-characters!",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		Issuer:        "tulpar-bg-test",
	}, func() time.Time { return *now })

	svc := auth.NewService(store, hasher, tokens, jobs, nil, aud, func() time.Time { return *now })
	return svc, store, jobs, aud, hasher
}

func TestAuthService_RegisterLoginRefreshAndReuseDetection(t *testing.T) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	svc, _, jobs, aud, hasher := newTestAuthService(&now, config.Argon2{MemoryKB: 4096, Iterations: 1, Parallelism: 1})
	ctx := context.Background()

	// 1. Register creates user, tokens, verification email job, and audit event.
	regRes, err := svc.Register(ctx, auth.RegisterInput{
		Email:       "Zafer@Tulpar.dev",
		Password:    "Password123!",
		DisplayName: "Zafer",
	})
	require.NoError(t, err)
	require.Equal(t, "zafer@tulpar.dev", regRes.User.Email)
	require.NotEmpty(t, regRes.Tokens.AccessToken)
	require.NotEmpty(t, regRes.Tokens.RefreshToken)
	require.Len(t, jobs.enqueued, 1)

	verifyJob, ok := jobs.enqueued[0].(auth.SendVerificationEmailArgs)
	require.True(t, ok)

	// 2. Duplicate register returns conflict.
	_, err = svc.Register(ctx, auth.RegisterInput{Email: "zafer@tulpar.dev", Password: "Password123!", DisplayName: "Dup"})
	require.ErrorIs(t, err, auth.ErrEmailAlreadyExists)

	// 3. Unknown email triggers DummyVerify timing mitigation.
	_, err = svc.Login(ctx, auth.LoginInput{Email: "missing@tulpar.dev", Password: "Password123!"})
	require.ErrorIs(t, err, auth.ErrInvalidCredentials)
	require.Equal(t, 1, hasher.dummyCalled)

	// 4. Refresh rotation issues new pair and invalidates previous token.
	rotRes, err := svc.Refresh(ctx, regRes.Tokens.RefreshToken, "test-agent")
	require.NoError(t, err)
	require.NotEqual(t, regRes.Tokens.RefreshToken, rotRes.Tokens.RefreshToken)

	// 5. Reusing already-rotated token triggers family revocation.
	_, err = svc.Refresh(ctx, regRes.Tokens.RefreshToken, "attacker-agent")
	require.ErrorIs(t, err, auth.ErrRefreshTokenReused)
	require.Contains(t, aud.actions, "auth.refresh_token_reused")

	// Even the legitimate latest token in the family must now fail!
	_, err = svc.Refresh(ctx, rotRes.Tokens.RefreshToken, "legit-agent")
	require.ErrorIs(t, err, auth.ErrRefreshTokenReused)

	// 6. Email verification + password reset revokes sessions cleanly.
	require.NoError(t, svc.VerifyEmail(ctx, verifyJob.Token))
	require.NoError(t, svc.ForgotPassword(ctx, "unknown@tulpar.dev")) // non-existent email succeeds silently
	require.NoError(t, svc.ForgotPassword(ctx, "zafer@tulpar.dev"))
	require.Len(t, jobs.enqueued, 2)

	resetJob, ok := jobs.enqueued[1].(auth.SendPasswordResetEmailArgs)
	require.True(t, ok)
	require.NoError(t, svc.ResetPassword(ctx, resetJob.Token, "NewPassword456!"))

	_, err = svc.Login(ctx, auth.LoginInput{Email: "zafer@tulpar.dev", Password: "NewPassword456!"})
	require.NoError(t, err)
}

func TestAuthService_TransparentArgon2RehashOnLogin(t *testing.T) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	svcOld, store, _, _, _ := newTestAuthService(&now, config.Argon2{MemoryKB: 4096, Iterations: 1, Parallelism: 1})
	ctx := context.Background()

	res, err := svcOld.Register(ctx, auth.RegisterInput{
		Email:       "rehash@tulpar.dev",
		Password:    "Password123!",
		DisplayName: "Rehash User",
	})
	require.NoError(t, err)
	oldHash := store.users[res.User.ID].PasswordHash

	// Upgrade Argon2 config and wire service sharing the same store.
	higherHasher := platformauth.NewPasswordHasher(config.Argon2{MemoryKB: 8192, Iterations: 2, Parallelism: 1})
	tokens := platformauth.NewTokenManager(config.JWT{
		AccessSecret:  "test-access-secret-minimum-32-characters!!",
		RefreshSecret: "test-refresh-secret-minimum-32-characters!",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		Issuer:        "tulpar-bg-test",
	}, func() time.Time { return now })
	svcNew := auth.NewService(store, higherHasher, tokens, nil, nil, nil, func() time.Time { return now })

	_, err = svcNew.Login(ctx, auth.LoginInput{Email: "rehash@tulpar.dev", Password: "Password123!"})
	require.NoError(t, err)
	require.NotEqual(t, oldHash, store.users[res.User.ID].PasswordHash)
	require.False(t, higherHasher.NeedsRehash(store.users[res.User.ID].PasswordHash))
}
