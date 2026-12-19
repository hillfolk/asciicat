package app

import "github.com/hillfolk/asciicat/app/store"

// App holds application-wide dependencies (config, clients, services). As the
// CLI grows, add fields here and construct them in NewApp so commands receive a
// fully-wired application.
type App struct {
	Store *store.Store
	Users *store.UserRepository
}

// NewApp wires the application's dependencies around an open Store. The caller
// owns the Store's lifecycle and should defer app.Close() to release the pool.
func NewApp(s *store.Store) *App {
	return &App{
		Store: s,
		Users: store.NewUserRepository(s),
	}
}

// Close releases the underlying database connection pool. It is safe to call on
// an App whose Store was never set.
func (a *App) Close() error {
	if a.Store == nil {
		return nil
	}
	return a.Store.Close()
}
