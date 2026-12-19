package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestRepo spins up an isolated in-memory database per test. ":memory:"
// databases live only for the lifetime of the connection, so no cleanup or
// temp files are needed.
func newTestRepo(t *testing.T) (*UserRepository, context.Context) {
	t.Helper()
	s, err := Connect(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	repo := NewUserRepository(s)
	ctx := context.Background()
	require.NoError(t, repo.EnsureSchema(ctx))
	return repo, ctx
}

func TestUserRepository_CreateAndGetByID(t *testing.T) {
	repo, ctx := newTestRepo(t)

	created, err := repo.Create(ctx, "ada@example.com", "Ada Lovelace")
	require.NoError(t, err)
	assert.NotZero(t, created.ID)
	assert.False(t, created.CreatedAt.IsZero())

	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, got.ID)
	assert.Equal(t, "ada@example.com", got.Email)
	assert.Equal(t, "Ada Lovelace", got.Name)
}

func TestUserRepository_GetByID_NotFound(t *testing.T) {
	repo, ctx := newTestRepo(t)

	_, err := repo.GetByID(ctx, 999)
	assert.ErrorIs(t, err, ErrUserNotFound)
}

func TestUserRepository_List(t *testing.T) {
	repo, ctx := newTestRepo(t)

	_, err := repo.Create(ctx, "a@example.com", "Alpha")
	require.NoError(t, err)
	_, err = repo.Create(ctx, "b@example.com", "Beta")
	require.NoError(t, err)

	users, err := repo.List(ctx)
	require.NoError(t, err)
	assert.Len(t, users, 2)
}

func TestUserRepository_Delete(t *testing.T) {
	repo, ctx := newTestRepo(t)

	u, err := repo.Create(ctx, "c@example.com", "Gamma")
	require.NoError(t, err)

	require.NoError(t, repo.Delete(ctx, u.ID))

	_, err = repo.GetByID(ctx, u.ID)
	assert.ErrorIs(t, err, ErrUserNotFound)

	// Deleting again reports not found.
	assert.ErrorIs(t, repo.Delete(ctx, u.ID), ErrUserNotFound)
}

func TestUserRepository_Create_DuplicateEmail(t *testing.T) {
	repo, ctx := newTestRepo(t)

	_, err := repo.Create(ctx, "dup@example.com", "First")
	require.NoError(t, err)

	// The UNIQUE constraint on email should reject the second insert.
	_, err = repo.Create(ctx, "dup@example.com", "Second")
	assert.Error(t, err)
}
