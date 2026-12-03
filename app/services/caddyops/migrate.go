package caddyops

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"sync"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the "sqlite" driver for goose
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// gooseMu serialises Migrate: goose keeps package-global base FS and dialect.
var gooseMu sync.Mutex

// Migrate runs all pending goose migrations against the caddyops database at dsn.
// Production/daemon paths must use this (or equivalent versioned files) — never
// unchecked GORM AutoMigrate (constraints.md).
func Migrate(ctx context.Context, dsn string) error {
	gooseMu.Lock()
	defer gooseMu.Unlock()
	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("caddyops: set goose dialect: %w", err)
	}

	db, err := sql.Open("sqlite", withTimeFormat(dsn))
	if err != nil {
		return fmt.Errorf("caddyops: open for goose: %w", err)
	}
	defer db.Close()

	if err := goose.UpContext(ctx, db, "migrations"); err != nil {
		return fmt.Errorf("caddyops: goose up: %w", err)
	}
	return nil
}
