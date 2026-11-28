package auth_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/modules/auth"
	"github.com/tulpar/tulpar-bg/tests/testutil"
)

func TestAuthRepository_PostgresLifecycle(t *testing.T) {
	if os.Getenv("DB_URL") == "" {
		t.Skip("DB_URL not configured; skipping postgres auth repository test")
	}

	pool := testutil.OpenTestPool(t)
	repo := auth.NewRepository(pool)
	ctx := context.Background()

	uid := uuid.New()
	email := fmt.Sprintf("authrepo-%s@tulpar.dev", uid)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, uid)
	})

	u, err := repo.CreateUser(ctx, uid, email, "hash-a", "Repo User", auth.DefaultRole)
	require.NoError(t, err)
	require.Equal(t, email, u.Email)

	_, err = repo.CreateUser(ctx, uuid.New(), email, "hash-a", "Dup", auth.DefaultRole)
	require.ErrorIs(t, err, auth.ErrEmailAlreadyExists)

	byEmail, err := repo.GetUserByEmail(ctx, email)
	require.NoError(t, err)
	require.Equal(t, uid, byEmail.ID)

	byID, err := repo.GetUserByID(ctx, uid)
	require.NoError(t, err)
	require.Equal(t, email, byID.Email)

	require.NoError(t, repo.UpdateUserPassword(ctx, uid, "hash-b"))
	require.NoError(t, repo.MarkEmailVerified(ctx, uid))

	famID := uuid.New()
	sessID := uuid.New()
	tokenHash := "sha256-" + uuid.NewString()
	require.NoError(t, repo.CreateSession(ctx, auth.Session{
		ID:               sessID,
		UserID:           uid,
		FamilyID:         famID,
		RefreshTokenHash: tokenHash,
		UserAgent:        "test-ua",
		ExpiresAt:        time.Now().UTC().Add(time.Hour),
	}))

	sess, err := repo.GetSessionByTokenHash(ctx, tokenHash)
	require.NoError(t, err)
	require.Nil(t, sess.RevokedAt)

	require.NoError(t, repo.RevokeSessionByID(ctx, sessID))
	revoked, err := repo.GetSessionByTokenHash(ctx, tokenHash)
	require.NoError(t, err)
	require.NotNil(t, revoked.RevokedAt)

	require.NoError(t, repo.RevokeSessionFamily(ctx, famID))
	require.NoError(t, repo.RevokeAllUserSessions(ctx, uid))
	_, err = repo.GetSessionByTokenHash(ctx, "missing-hash")
	require.ErrorIs(t, err, auth.ErrInvalidRefreshToken)
}
