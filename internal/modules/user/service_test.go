package user_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/tulpar/tulpar-bg/internal/modules/user"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
	"github.com/tulpar/tulpar-bg/internal/shared/pagination"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type fakeUserStore struct {
	users map[uuid.UUID]user.User
	order []uuid.UUID
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{users: make(map[uuid.UUID]user.User)}
}

func (f *fakeUserStore) GetByID(_ context.Context, id uuid.UUID) (user.User, error) {
	u, ok := f.users[id]
	if !ok {
		return user.User{}, user.ErrUserNotFound
	}
	return u, nil
}

func (f *fakeUserStore) List(_ context.Context, cursor pagination.Cursor) (user.ListResult, error) {
	out := make([]user.User, 0, len(f.order))
	for _, id := range f.order {
		if u, ok := f.users[id]; ok {
			out = append(out, u)
		}
	}
	if len(out) > cursor.Limit {
		next := out[cursor.Limit-1].ID
		return user.ListResult{Items: out[:cursor.Limit], NextCursor: &next, HasMore: true}, nil
	}
	return user.ListResult{Items: out}, nil
}

func (f *fakeUserStore) Create(_ context.Context, id uuid.UUID, email, hash, displayName, role string) (user.User, error) {
	for _, u := range f.users {
		if u.Email == email {
			return user.User{}, user.ErrEmailExists
		}
	}
	now := time.Now().UTC()
	u := user.User{ID: id, Email: email, PasswordHash: hash, DisplayName: displayName, Role: role, CreatedAt: now, UpdatedAt: now}
	f.users[id] = u
	f.order = append([]uuid.UUID{id}, f.order...)
	return u, nil
}

func (f *fakeUserStore) UpdateProfile(_ context.Context, id uuid.UUID, displayName string) (user.User, error) {
	u, ok := f.users[id]
	if !ok {
		return user.User{}, user.ErrUserNotFound
	}
	u.DisplayName = displayName
	f.users[id] = u
	return u, nil
}

func (f *fakeUserStore) SoftDelete(_ context.Context, id uuid.UUID) error {
	if _, ok := f.users[id]; !ok {
		return user.ErrUserNotFound
	}
	delete(f.users, id)
	return nil
}

type noopHasher struct{}

func (noopHasher) Hash(p string) (string, error) { return "hashed-" + p, nil }

func TestUserService_RBACAndCRUD(t *testing.T) {
	store := newFakeUserStore()
	svc := user.NewService(store, noopHasher{}, nil, nil)
	ctx := context.Background()

	adminID := uuid.New()
	_, err := store.Create(ctx, adminID, "admin@tulpar.dev", "h", "Admin", user.RoleAdmin)
	require.NoError(t, err)

	// Non-admin cannot list or create users.
	_, err = svc.List(ctx, user.RoleUser, pagination.Clamp(nil, 10))
	require.ErrorIs(t, err, user.ErrForbidden)

	_, err = svc.AdminCreate(ctx, uuid.New(), user.RoleUser, user.CreateInput{
		Email: "x@tulpar.dev", Password: "Password123!", DisplayName: "User X",
	})
	require.ErrorIs(t, err, user.ErrForbidden)

	// Admin creates user cleanly.
	created, err := svc.AdminCreate(ctx, adminID, user.RoleAdmin, user.CreateInput{
		Email: "member@tulpar.dev", Password: "Password123!", DisplayName: "Member", Role: user.RoleUser,
	})
	require.NoError(t, err)

	// Self update validates length and succeeds.
	_, err = svc.UpdateMe(ctx, created.ID, "a")
	var appErr *errs.Error
	require.True(t, errors.As(err, &appErr))

	updated, err := svc.UpdateMe(ctx, created.ID, "Updated Name")
	require.NoError(t, err)
	require.Equal(t, "Updated Name", updated.DisplayName)

	// User cannot read another user's record, admin can.
	_, err = svc.GetByID(ctx, created.ID, user.RoleUser, adminID)
	require.ErrorIs(t, err, user.ErrForbidden)

	got, err := svc.GetByID(ctx, created.ID, user.RoleUser, created.ID)
	require.NoError(t, err)
	require.Equal(t, updated.ID, got.ID)

	// Admin list & soft delete.
	list, err := svc.List(ctx, user.RoleAdmin, pagination.Clamp(nil, 20))
	require.NoError(t, err)
	require.Len(t, list.Items, 2)

	require.NoError(t, svc.Delete(ctx, adminID, user.RoleAdmin, created.ID))
	_, err = svc.GetMe(ctx, created.ID)
	require.ErrorIs(t, err, user.ErrUserNotFound)
}
