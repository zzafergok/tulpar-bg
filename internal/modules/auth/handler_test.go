package auth_test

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
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/config"
	httpserver "github.com/tulpar/tulpar-bg/internal/http"
	"github.com/tulpar/tulpar-bg/internal/modules/auth"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/platform/mail"
)

type captureMailer struct {
	msgs []mail.Message
}

func (m *captureMailer) Send(_ context.Context, msg mail.Message) error {
	m.msgs = append(m.msgs, msg)
	return nil
}

func TestAuthWorkersAndHandlerEndpoints(t *testing.T) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	store := newFakeStore()
	jobs := &fakeJobs{}
	aud := &fakeAudit{}
	hasher := platformauth.NewPasswordHasher(config.Argon2{MemoryKB: 4096, Iterations: 1, Parallelism: 1})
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
	tokens := platformauth.NewTokenManager(cfg.JWT, func() time.Time { return now })
	svc := auth.NewService(store, hasher, tokens, jobs, nil, aud, func() time.Time { return now })
	handler := auth.NewHandler(svc)
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))

	router, err := httpserver.NewRouter(httpserver.RouterDeps{
		Config:          cfg,
		Logger:          discardLog,
		Tokens:          tokens,
		StrictServer:    httpserver.NewStrictServer(handler, nil),
		RateLimitPerMin: 1000,
	})
	require.NoError(t, err)

	// Register
	regBody := bytes.NewBufferString(`{"email":"h@tulpar.dev","password":"Password123!","displayName":"Handler User"}`)
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", regBody)
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, regReq)
	require.Equal(t, http.StatusCreated, regRec.Code)

	var env struct {
		Data struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(regRec.Body.Bytes(), &env))

	// Verify email using worker arg token
	vJob := jobs.enqueued[0].(auth.SendVerificationEmailArgs)
	verReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/verify-email", bytes.NewBufferString(`{"token":"`+vJob.Token+`"}`))
	verReq.Header.Set("Content-Type", "application/json")
	verRec := httptest.NewRecorder()
	router.ServeHTTP(verRec, verReq)
	require.Equal(t, http.StatusOK, verRec.Code)

	// Login
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"h@tulpar.dev","password":"Password123!"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusOK, loginRec.Code)
	require.NoError(t, json.Unmarshal(loginRec.Body.Bytes(), &env))

	// Refresh
	refReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewBufferString(`{"refreshToken":"`+env.Data.RefreshToken+`"}`))
	refReq.Header.Set("Content-Type", "application/json")
	refRec := httptest.NewRecorder()
	router.ServeHTTP(refRec, refReq)
	require.Equal(t, http.StatusOK, refRec.Code)
	require.NoError(t, json.Unmarshal(refRec.Body.Bytes(), &env))

	// Forgot + Reset Password
	fpReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", bytes.NewBufferString(`{"email":"h@tulpar.dev"}`))
	fpReq.Header.Set("Content-Type", "application/json")
	fpRec := httptest.NewRecorder()
	router.ServeHTTP(fpRec, fpReq)
	require.Equal(t, http.StatusOK, fpRec.Code)

	rJob := jobs.enqueued[1].(auth.SendPasswordResetEmailArgs)
	rpReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password", bytes.NewBufferString(`{"token":"`+rJob.Token+`","newPassword":"NewPassword123!"}`))
	rpReq.Header.Set("Content-Type", "application/json")
	rpRec := httptest.NewRecorder()
	router.ServeHTTP(rpRec, rpReq)
	require.Equal(t, http.StatusOK, rpRec.Code)

	// Logout and LogoutAll
	loReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", bytes.NewBufferString(`{"refreshToken":"`+env.Data.RefreshToken+`"}`))
	loReq.Header.Set("Content-Type", "application/json")
	loRec := httptest.NewRecorder()
	router.ServeHTTP(loRec, loReq)
	require.Equal(t, http.StatusOK, loRec.Code)

	loaReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout-all", nil)
	loaReq.Header.Set("Authorization", "Bearer "+env.Data.AccessToken)
	loaRec := httptest.NewRecorder()
	router.ServeHTTP(loaRec, loaReq)
	require.Equal(t, http.StatusOK, loaRec.Code)

	// Test workers directly
	mailer := &captureMailer{}
	vw := auth.NewSendVerificationEmailWorker(mailer, discardLog)
	require.Equal(t, "auth.send_verification_email", vJob.Kind())
	require.NoError(t, vw.Work(context.Background(), &river.Job[auth.SendVerificationEmailArgs]{Args: vJob}))

	rw := auth.NewSendPasswordResetEmailWorker(mailer, discardLog)
	require.Equal(t, "auth.send_password_reset_email", rJob.Kind())
	require.NoError(t, rw.Work(context.Background(), &river.Job[auth.SendPasswordResetEmailArgs]{Args: rJob}))
	require.Len(t, mailer.msgs, 2)
	_ = uuid.Nil
}
