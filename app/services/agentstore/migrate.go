package agentstore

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

// Migrate runs all pending goose migrations against the agentstore database at dsn.
func Migrate(ctx context.Context, dsn string) error {
	gooseMu.Lock()
	defer gooseMu.Unlock()
	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("agentstore: set goose dialect: %w", err)
	}

	db, err := sql.Open("sqlite", withTimeFormat(dsn))
	if err != nil {
		return fmt.Errorf("agentstore: open for goose: %w", err)
	}
	defer db.Close()

	if err := goose.UpContext(ctx, db, "migrations"); err != nil {
		return fmt.Errorf("agentstore: goose up: %w", err)
	}
	return nil
}
