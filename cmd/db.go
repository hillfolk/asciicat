package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/hillfolk/asciicat/app"
	"github.com/hillfolk/asciicat/app/store"
)

// dbDSN is bound to the persistent --db-dsn flag and shared by all db
// subcommands. It falls back to the APP_DB_DSN environment variable, then to a
// local file.
var dbDSN string

var dbCmd = &cobra.Command{
	Use:   "db",
	Short: "Demonstrate the sqlx-backed data layer (sample users table)",
	Long: `db shows how the application wires an sqlx-backed store into App.

It uses a pure-Go SQLite database (no CGO). Set the connection string with
--db-dsn or the APP_DB_DSN environment variable; it defaults to ./app.db.`,
}

var dbAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Insert a sample user",
	RunE: func(cmd *cobra.Command, _ []string) error {
		email, _ := cmd.Flags().GetString("email")
		name, _ := cmd.Flags().GetString("name")

		return withApp(cmd.Context(), func(a *app.App) error {
			u, err := a.Users.Create(cmd.Context(), email, name)
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "created user #%d: %s <%s>\n", u.ID, u.Name, u.Email)
			return nil
		})
	},
}

var dbListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all users",
	RunE: func(cmd *cobra.Command, _ []string) error {
		return withApp(cmd.Context(), func(a *app.App) error {
			users, err := a.Users.List(cmd.Context())
			if err != nil {
				return err
			}
			if len(users) == 0 {
				fmt.Fprintln(os.Stdout, "no users yet — try: db add --email a@b.com --name Ada")
				return nil
			}
			for _, u := range users {
				fmt.Fprintf(os.Stdout, "#%d  %-24s %s\n", u.ID, u.Email, u.Name)
			}
			return nil
		})
	},
}

// withApp connects to the database, wires an App, ensures the schema exists,
// runs fn, and always closes the pool. Centralising this keeps each subcommand
// focused on its own logic.
func withApp(ctx context.Context, fn func(*app.App) error) error {
	s, err := store.Connect(resolveDSN())
	if err != nil {
		return err
	}
	a := app.NewApp(s)
	defer func() { _ = a.Close() }()

	if err := a.Users.EnsureSchema(ctx); err != nil {
		return err
	}
	return fn(a)
}

func resolveDSN() string {
	if dbDSN != "" {
		return dbDSN
	}
	if env := os.Getenv("APP_DB_DSN"); env != "" {
		return env
	}
	return "app.db"
}

func init() {
	dbCmd.PersistentFlags().StringVar(&dbDSN, "db-dsn", "", "database DSN (default: $APP_DB_DSN or ./app.db)")

	dbAddCmd.Flags().String("email", "", "user email (required)")
	dbAddCmd.Flags().String("name", "", "user name (required)")
	_ = dbAddCmd.MarkFlagRequired("email")
	_ = dbAddCmd.MarkFlagRequired("name")

	dbCmd.AddCommand(dbAddCmd, dbListCmd)
	rootCmd.AddCommand(dbCmd)
}
