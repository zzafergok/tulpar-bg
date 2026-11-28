package user_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/config"
	httpserver "github.com/tulpar/tulpar-bg/internal/http"
	"github.com/tulpar/tulpar-bg/internal/modules/user"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
)

func TestUserHTTP_RouterValidationAuthAndRBAC(t *testing.T) {
	store := newFakeUserStore()
	userID := uuid.New()
	_, err := store.Create(context.Background(), userID, "user@tulpar.dev", "h", "Normal User", user.RoleUser)
	require.NoError(t, err)

	cfg := config.Config{
		Env: "test",
		HTTP: config.HTTP{
			CORSOrigins:  []string{"*"},
			MaxBodyBytes: 1048576,
		},
		JWT: config.JWT{
			AccessSecret:  "test-access-secret-minimum-32-characters!!",
			RefreshSecret: "test-refresh-secret-minimum-32-characters!",
			AccessTTL:     15 * time.Minute,
			RefreshTTL:    24 * time.Hour,
			Issuer:        "tulpar-bg-test",
		},
	}

	tokens := platformauth.NewTokenManager(cfg.JWT, nil)
	userHandler := user.NewHandler(user.NewService(store, noopHasher{}, nil, nil))
	strictServer := httpserver.NewStrictServer(nil, userHandler)
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))

	router, err := httpserver.NewRouter(httpserver.RouterDeps{
		Config:          cfg,
		Logger:          discardLog,
		Tokens:          tokens,
		Health:          httpserver.NewHealthHandler(nil, nil),
		StrictServer:    strictServer,
		RateLimitPerMin: 1000,
	})
	require.NoError(t, err)

	// 1. Live healthcheck works without auth and attaches X-Request-Id.
	liveReq := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	liveRec := httptest.NewRecorder()
	router.ServeHTTP(liveRec, liveReq)
	require.Equal(t, http.StatusOK, liveRec.Code)
	require.NotEmpty(t, liveRec.Header().Get("X-Request-Id"))

	// 2. Unauthenticated GET /api/v1/users/me returns 401.
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	require.Equal(t, http.StatusUnauthorized, unauthRec.Code)

	// 3. Valid JWT gets user profile cleanly.
	token, err := tokens.SignAccessToken(userID, uuid.New(), user.RoleUser)
	require.NoError(t, err)

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+token)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	require.Equal(t, http.StatusOK, meRec.Code)

	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Email string `json:"email"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(meRec.Body.Bytes(), &body))
	require.True(t, body.Success)
	require.Equal(t, "user@tulpar.dev", body.Data.Email)

	// 4. Invalid OpenAPI schema payload (displayName too short) rejected by validator before handler.
	badPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(`{"displayName":"x"}`))
	badPatch.Header.Set("Authorization", "Bearer "+token)
	badPatch.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badPatch)
	require.Equal(t, http.StatusUnprocessableEntity, badRec.Code)

	// 5. Normal user hitting admin-only list receives 403 Forbidden.
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	listReq.Header.Set("Authorization", "Bearer "+token)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	require.Equal(t, http.StatusForbidden, listRec.Code)

	// 6. Valid UpdateMe succeeds.
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(`{"displayName":"Updated Name"}`))
	patchReq.Header.Set("Authorization", "Bearer "+token)
	patchReq.Header.Set("Content-Type", "application/json")
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)
	require.Equal(t, http.StatusOK, patchRec.Code)

	// 7. Admin endpoints (create, list, get, delete) work with admin role.
	adminID := uuid.New()
	adminToken, err := tokens.SignAccessToken(adminID, uuid.New(), user.RoleAdmin)
	require.NoError(t, err)

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(`{"email":"newadmin@tulpar.dev","password":"Password123!","displayName":"Created User","role":"user"}`))
	createReq.Header.Set("Authorization", "Bearer "+adminToken)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	require.Equal(t, http.StatusCreated, createRec.Code)

	var createdEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &createdEnv))

	adminListReq := httptest.NewRequest(http.MethodGet, "/api/v1/users?limit=10", nil)
	adminListReq.Header.Set("Authorization", "Bearer "+adminToken)
	adminListRec := httptest.NewRecorder()
	router.ServeHTTP(adminListRec, adminListReq)
	require.Equal(t, http.StatusOK, adminListRec.Code)

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/users/"+createdEnv.Data.ID, nil)
	getReq.Header.Set("Authorization", "Bearer "+adminToken)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/users/"+createdEnv.Data.ID, nil)
	delReq.Header.Set("Authorization", "Bearer "+adminToken)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code)
}
