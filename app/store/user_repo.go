package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrUserNotFound is returned by lookups that match no rows. Callers should
// check it with errors.Is rather than comparing against sql.ErrNoRows, which
// is an implementation detail of this layer.
var ErrUserNotFound = errors.New("store: user not found")

// User is a sample entity. The `db` struct tags tell sqlx which column maps to
// which field; without them sqlx falls back to matching by (case-insensitive)
// field name.
type User struct {
	ID        int64     `db:"id"`
	Email     string    `db:"email"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

// UserRepository is the data-access boundary for users.
type UserRepository struct {
	db *Store
}

// NewUserRepository builds a repository bound to the given Store.
func NewUserRepository(s *Store) *UserRepository {
	return &UserRepository{db: s}
}

const userSchema = `
CREATE TABLE IF NOT EXISTS users (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    email      TEXT     NOT NULL UNIQUE,
    name       TEXT     NOT NULL,
    created_at DATETIME NOT NULL
);`

// EnsureSchema creates the users table if it does not already exist. This is a
// pragmatic bootstrap for a template — in a production app you'd replace it
// with a dedicated migration tool (e.g. golang-migrate or pressly/goose).
func (r *UserRepository) EnsureSchema(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, userSchema); err != nil {
		return fmt.Errorf("ensure users schema: %w", err)
	}
	return nil
}

// Create inserts a user and returns it with the generated ID populated.
func (r *UserRepository) Create(ctx context.Context, email, name string) (*User, error) {
	u := &User{Email: email, Name: name, CreatedAt: time.Now().UTC()}
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (email, name, created_at) VALUES (?, ?, ?)`,
		u.Email, u.Name, u.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("create user: last insert id: %w", err)
	}
	u.ID = id
	return u, nil
}

// GetByID fetches a single user by primary key. GetContext scans exactly one
// row into the struct and returns sql.ErrNoRows when nothing matches, which we
// translate to ErrUserNotFound.
func (r *UserRepository) GetByID(ctx context.Context, id int64) (*User, error) {
	var u User
	err := r.db.GetContext(ctx, &u,
		`SELECT id, email, name, created_at FROM users WHERE id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get user %d: %w", id, err)
	}
	return &u, nil
}

// List returns all users ordered by creation time. SelectContext scans every
// returned row into the slice in a single call.
func (r *UserRepository) List(ctx context.Context) ([]User, error) {
	var users []User
	if err := r.db.SelectContext(ctx, &users,
		`SELECT id, email, name, created_at FROM users ORDER BY created_at, id`); err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

// Delete removes a user by ID, returning ErrUserNotFound when no row matched.
func (r *UserRepository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete user %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete user %d: rows affected: %w", id, err)
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// Update persists changes to a user's mutable fields (email and name).
//
// TODO(learning): this method is intentionally left for you to implement — it's
// the one repository method with a real design choice to make. See the note at
// the end of the assistant's message for the trade-offs (full-row UPDATE vs.
// COALESCE-based partial update, positional vs. sqlx named parameters, and how
// to signal "user not found"). A reference full-row implementation:
//
//	res, err := r.db.ExecContext(ctx,
//	    `UPDATE users SET email = ?, name = ? WHERE id = ?`,
//	    u.Email, u.Name, u.ID)
//	... then check RowsAffected() == 0 -> ErrUserNotFound
func (r *UserRepository) Update(ctx context.Context, u *User) error {
	return errors.New("store: UserRepository.Update not implemented yet")
}
