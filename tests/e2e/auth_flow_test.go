package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/app"
	"github.com/tulpar/tulpar-bg/tests/testutil"
)

func TestE2E_AuthFlowWithRealPostgresAndRedis(t *testing.T) {
	dbURL := os.Getenv("DB_URL")
	redisURL := os.Getenv("REDIS_URL")
	if dbURL == "" {
		t.Skip("DB_URL not set; skipping full E2E flow test")
	}

	ctx := context.Background()
	pool := testutil.OpenTestPool(t)
	_ = pool

	cfg := testutil.FastTestConfig(dbURL, redisURL)
	application, err := app.New(ctx, cfg, false)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = application.Close(context.Background())
	})

	email := fmt.Sprintf("e2e-%s@tulpar.dev", uuid.NewString())
	t.Cleanup(func() {
		_, _ = application.Pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email)
	})

	srv := httptest.NewServer(application.Router)
	defer srv.Close()

	// 1. Readiness check against live Postgres (+ Redis if configured).
	readyResp, err := http.Get(srv.URL + "/health/ready")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, readyResp.StatusCode)
	_ = readyResp.Body.Close()

	// 2. Register user with Idempotency-Key.
	regBody, _ := json.Marshal(map[string]string{
		"email":       email,
		"password":    "Password123!",
		"displayName": "E2E User",
	})
	idemKey := "reg-" + uuid.NewString()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idemKey)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var authEnv struct {
		Success bool `json:"success"`
		Data    struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&authEnv))
	_ = resp.Body.Close()
	require.True(t, authEnv.Success)
	require.NotEmpty(t, authEnv.Data.AccessToken)

	// Replaying identical Idempotency-Key returns cached 201 with Idempotency-Replayed header.
	replayReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/auth/register", bytes.NewReader(regBody))
	replayReq.Header.Set("Content-Type", "application/json")
	replayReq.Header.Set("Idempotency-Key", idemKey)
	replayResp, err := http.DefaultClient.Do(replayReq)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, replayResp.StatusCode)
	require.Equal(t, "true", replayResp.Header.Get("Idempotency-Replayed"))
	_ = replayResp.Body.Close()

	// 3. Refresh token rotation & reuse detection.
	refreshPayload, _ := json.Marshal(map[string]string{"refreshToken": authEnv.Data.RefreshToken})
	rotResp, err := http.Post(srv.URL+"/api/v1/auth/refresh", "application/json", bytes.NewReader(refreshPayload))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rotResp.StatusCode)
	var rotEnv struct {
		Data struct {
			RefreshToken string `json:"refreshToken"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(rotResp.Body).Decode(&rotEnv))
	_ = rotResp.Body.Close()
	require.NotEqual(t, authEnv.Data.RefreshToken, rotEnv.Data.RefreshToken)

	// Reusing old refresh token returns 401 and revokes entire family.
	reuseResp, err := http.Post(srv.URL+"/api/v1/auth/refresh", "application/json", bytes.NewReader(refreshPayload))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, reuseResp.StatusCode)
	_ = reuseResp.Body.Close()

	// Latest refresh token from same family is now invalid too.
	latestPayload, _ := json.Marshal(map[string]string{"refreshToken": rotEnv.Data.RefreshToken})
	revokedResp, err := http.Post(srv.URL+"/api/v1/auth/refresh", "application/json", bytes.NewReader(latestPayload))
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, revokedResp.StatusCode)
	_ = revokedResp.Body.Close()
}
