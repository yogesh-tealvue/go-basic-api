// Package dbmigrate applies the SQL files in the migrations folder.
//
// golang-migrate tracks progress in a table it creates itself,
// schema_migrations. Each applied file records its numeric version.
// Up runs every file whose version is newer than that row. Down runs
// the matching .down.sql and moves the recorded version back.
package dbmigrate

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/yogesh-tealvue/go-basic-api/migrations"
)

// Up applies every pending migration.
// ErrNoChange means the database is already at the latest version, which
// is a successful startup, not a failure. The server calls this on every boot.
func Up(databaseURL string) error {
	return run(databaseURL, func(m *migrate.Migrate) error {
		err := m.Up()
		if errors.Is(err, migrate.ErrNoChange) {
			return nil
		}
		return err
	})
}

// Down rolls back the most recent migration (one version).
// It does not drop the whole history in one call. Run it again to step
// back further. ErrNoChange means there is nothing left to roll back.
func Down(databaseURL string) error {
	return run(databaseURL, func(m *migrate.Migrate) error {
		err := m.Steps(-1)
		if errors.Is(err, migrate.ErrNoChange) {
			return nil
		}
		return err
	})
}

func run(databaseURL string, fn func(*migrate.Migrate) error) error {
	src, err := iofs.New(migrations.Files, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	// golang-migrate selects its database driver from the URL scheme.
	// The pgx v5 driver registers itself as "pgx5". pgxpool, and the
	// DATABASE_URL you set in GoLand, use the ordinary postgres:// form.
	// Rewrite the scheme here so one environment variable serves both.
	pgxURL, err := pgx5URL(databaseURL)
	if err != nil {
		return err
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgxURL)
	if err != nil {
		return fmt.Errorf("connect for migrations: %w", err)
	}
	migErr := fn(m)
	srcErr, dbErr := m.Close()
	if migErr != nil {
		return fmt.Errorf("migrate: %w", migErr)
	}
	if err := errors.Join(srcErr, dbErr); err != nil {
		return fmt.Errorf("close migrate: %w", err)
	}
	return nil
}

func pgx5URL(databaseURL string) (string, error) {
	u, err := url.Parse(databaseURL)
	if err != nil {
		return "", fmt.Errorf("DATABASE_URL: %w", err)
	}
	switch u.Scheme {
	case "postgres", "postgresql":
		u.Scheme = "pgx5"
	case "pgx5":
	default:
		return "", fmt.Errorf("DATABASE_URL must start with postgres:// or postgresql://")
	}
	return u.String(), nil
}
