package auth_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/config"
	"github.com/tulpar/tulpar-bg/internal/platform/auth"
)

func TestPasswordHasher_HashVerifyAndRehash(t *testing.T) {
	lowCost := auth.NewPasswordHasher(config.Argon2{MemoryKB: 4096, Iterations: 1, Parallelism: 1})
	hash, err := lowCost.Hash("SuperSecret123!")
	require.NoError(t, err)

	ok, err := lowCost.Verify("SuperSecret123!", hash)
	require.NoError(t, err)
	require.True(t, ok)

	bad, err := lowCost.Verify("WrongPassword!", hash)
	require.NoError(t, err)
	require.False(t, bad)

	require.False(t, lowCost.NeedsRehash(hash))
	lowCost.DummyVerify("anything")

	higherCost := auth.NewPasswordHasher(config.Argon2{MemoryKB: 8192, Iterations: 2, Parallelism: 1})
	require.True(t, higherCost.NeedsRehash(hash))
}

func TestTokenManager_AccessOpaqueAndActionTokens(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tm := auth.NewTokenManager(config.JWT{
		AccessSecret:  "access-secret-minimum-32-characters!!",
		RefreshSecret: "refresh-secret-minimum-32-characters!",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		Issuer:        "tulpar-test",
	}, func() time.Time { return now })

	uid := uuid.New()
	sid := uuid.New()
	jwtStr, err := tm.SignAccessToken(uid, sid, "admin")
	require.NoError(t, err)

	claims, err := tm.VerifyAccessToken(jwtStr)
	require.NoError(t, err)
	require.Equal(t, uid, claims.UserID)
	require.Equal(t, sid, claims.SessionID)
	require.Equal(t, "admin", claims.Role)

	// Advance clock past AccessTTL to assert expiration check.
	now = now.Add(20 * time.Minute)
	_, err = tm.VerifyAccessToken(jwtStr)
	require.Error(t, err)

	raw, digest, err := tm.GenerateOpaqueToken()
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	require.True(t, auth.CompareTokenHash(digest, tm.HashToken(raw)))
	require.False(t, auth.CompareTokenHash(digest, tm.HashToken("different")))

	actionTok, err := tm.SignActionToken(uid, auth.PurposeVerifyEmail, time.Hour)
	require.NoError(t, err)
	parsedUID, err := tm.VerifyActionToken(actionTok, auth.PurposeVerifyEmail)
	require.NoError(t, err)
	require.Equal(t, uid, parsedUID)

	_, err = tm.VerifyActionToken(actionTok, auth.PurposeResetPassword)
	require.Error(t, err)
}
