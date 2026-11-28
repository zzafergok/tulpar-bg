package user_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tulpar/tulpar-bg/internal/modules/user"
	"github.com/tulpar/tulpar-bg/internal/shared/pagination"
	"github.com/tulpar/tulpar-bg/tests/testutil"
)

func TestUserRepository_PostgresCRUD(t *testing.T) {
	if os.Getenv("DB_URL") == "" {
		t.Skip("DB_URL not configured; skipping postgres user repository test")
	}

	pool := testutil.OpenTestPool(t)
	repo := user.NewRepository(pool)
	ctx := context.Background()

	id1 := uuid.New()
	id2 := uuid.New()
	email1 := fmt.Sprintf("u1-%s@tulpar.dev", id1)
	email2 := fmt.Sprintf("u2-%s@tulpar.dev", id2)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{id1, id2})
	})

	u1, err := repo.Create(ctx, id1, email1, "hash1", "User One", user.RoleUser)
	require.NoError(t, err)
	require.Equal(t, email1, u1.Email)

	_, err = repo.Create(ctx, uuid.New(), email1, "hash1", "Dup", user.RoleUser)
	require.ErrorIs(t, err, user.ErrEmailExists)

	u2, err := repo.Create(ctx, id2, email2, "hash2", "User Two", user.RoleAdmin)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, u1.ID)
	require.NoError(t, err)
	require.Equal(t, u1.Email, got.Email)

	updated, err := repo.UpdateProfile(ctx, u1.ID, "Updated One")
	require.NoError(t, err)
	require.Equal(t, "Updated One", updated.DisplayName)

	list, err := repo.List(ctx, pagination.Clamp(nil, 20))
	require.NoError(t, err)
	require.NotEmpty(t, list.Items)
	require.Equal(t, user.RoleAdmin, u2.Role)

	require.NoError(t, repo.SoftDelete(ctx, u1.ID))
	_, err = repo.GetByID(ctx, u1.ID)
	require.ErrorIs(t, err, user.ErrUserNotFound)
	require.ErrorIs(t, repo.SoftDelete(ctx, u1.ID), user.ErrUserNotFound)
}
