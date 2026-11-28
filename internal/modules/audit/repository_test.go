package audit_test

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/http/middleware"
	"github.com/tulpar/tulpar-bg/internal/modules/audit"
	"github.com/tulpar/tulpar-bg/tests/testutil"
)

func TestAuditRepository_Postgres(t *testing.T) {
	if os.Getenv("DB_URL") == "" {
		t.Skip("DB_URL not configured; skipping audit repository test")
	}

	pool := testutil.OpenTestPool(t)
	repo := audit.NewRepository(pool)
	svc := audit.NewService(repo, testutil.NewDiscardLogger(), nil)
	ctx := context.Background()

	id := uuid.New()
	err := svc.Record(ctx, nil, "audit.test_event", "system", id.String(), map[string]any{"ok": true})
	require.NoError(t, err)

	key := "idem-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM idempotency_keys WHERE key = $1`, key)
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_logs WHERE entity_id = $1`, id.String())
	})

	err = repo.PutIdempotencyRecord(ctx, middleware.IdempotencyRecord{
		Key:         key,
		RequestHash: "abc123",
		StatusCode:  http.StatusCreated,
		BodyJSON:    []byte(`{"ok":true}`),
		ExpiresAt:   time.Now().UTC().Add(time.Hour),
	})
	require.NoError(t, err)

	got, err := repo.GetIdempotencyRecord(ctx, key)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, got.StatusCode)
	require.Equal(t, "abc123", got.RequestHash)

	worker := audit.NewCleanupWorker(pool, testutil.NewDiscardLogger())
	require.Equal(t, "audit.cleanup_expired_records", (audit.CleanupExpiredRecordsArgs{}).Kind())
	require.NoError(t, worker.Work(ctx, &river.Job[audit.CleanupExpiredRecordsArgs]{}))
}
