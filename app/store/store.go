// Package store is the database-access layer for the application.
//
// It wraps a *sqlx.DB (which itself extends the standard database/sql) and
// exposes repositories that own the SQL for a given entity. Keeping SQL behind
// repositories keeps queries out of command/handler code and makes the data
// layer easy to test against an in-memory database.
package store

import (
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	// modernc.org/sqlite is a pure-Go SQLite driver: it registers itself under
	// the driver name "sqlite" and needs no CGO, so the binary still builds
	// statically and cross-compiles (matching the project's Docker/GoReleaser
	// setup). The blank import runs its init() to register the driver.
	_ "modernc.org/sqlite"
)

// Store is the single entry point for database access. Repositories are
// constructed from a Store so they all share one connection pool.
type Store struct {
	*sqlx.DB
}

// Connect opens a SQLite database at the given DSN and verifies it with a ping
// (sqlx.Connect = Open + Ping). It returns an error rather than panicking so
// the caller controls startup behaviour.
//
// Example DSNs:
//
//	"app.db"      a file in the working directory (created if missing)
//	":memory:"    an ephemeral in-memory database (handy for tests)
//	"file:app.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
func Connect(dsn string) (*Store, error) {
	db, err := sqlx.Connect("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: connect sqlite %q: %w", dsn, err)
	}

	// SQLite permits only a single writer at a time. Capping the pool to one
	// open connection serialises access through database/sql and avoids
	// "database is locked" errors — a safe default for a CLI. Raise this (and
	// enable WAL via the DSN) once your workload needs concurrent reads.
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(time.Hour)

	return &Store{DB: db}, nil
}
