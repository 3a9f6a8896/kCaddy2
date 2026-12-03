package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // pgx stdlib driver for goose
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/pg/*.sql
var pgMigrationsFS embed.FS

//go:embed migrations/sqlite/*.sql
var sqliteMigrationsFS embed.FS

// Migrate runs all pending goose migrations for the given DSN.
// DSN scheme determines the engine and migration set used.
func Migrate(ctx context.Context, connString string) error {
	if isPostgresDSN(connString) {
		return migratePostgres(ctx, connString)
	}
	if isSQLiteDSN(connString) {
		return migrateSQLite(ctx, connString)
	}
	return fmt.Errorf("store: unrecognised DSN scheme for migration: %s", connString)
}

func migratePostgres(ctx context.Context, connString string) error {
	goose.SetBaseFS(pgMigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("store: set goose dialect: %w", err)
	}
	db, err := sql.Open("pgx", connString)
	if err != nil {
		return fmt.Errorf("store: open sql for goose: %w", err)
	}
	defer db.Close()
	if err := goose.UpContext(ctx, db, "migrations/pg"); err != nil {
		return fmt.Errorf("store: goose up (pg): %w", err)
	}
	return nil
}

func migrateSQLite(ctx context.Context, connString string) error {
	goose.SetBaseFS(sqliteMigrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("store: set goose dialect: %w", err)
	}
	db, err := sql.Open("sqlite", sqliteDSN(connString))
	if err != nil {
		return fmt.Errorf("store: open sqlite for goose: %w", err)
	}
	defer db.Close()
	if err := goose.UpContext(ctx, db, "migrations/sqlite"); err != nil {
		return fmt.Errorf("store: goose up (sqlite): %w", err)
	}
	return nil
}
