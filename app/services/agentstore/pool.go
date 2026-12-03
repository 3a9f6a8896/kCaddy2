// Package agentstore is kcaddyd's local SQLite persistence layer: agent_state,
// event_outbox, local_log_index. It is the agent daemon's only
// storage — kcaddyd never opens app/services/store (Postgres, dual-engine)
// and this package never imports it back. Soft-delete / delivered_at only:
// nothing here issues a hard DELETE against durable rows.
package agentstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// Store holds the agent daemon's local SQLite connection.
type Store struct {
	db *sql.DB
}

// Open opens the agentstore SQLite database at dsn. dsn accepts a bare file
// path, a "sqlite://" prefixed path, or a SQLite URI (e.g.
// "file::memory:?cache=shared&_foreign_keys=on" for tests).
func Open(ctx context.Context, dsn string) (*Store, error) {
	sqlDB, err := sql.Open("sqlite", withTimeFormat(dsn))
	if err != nil {
		return nil, fmt.Errorf("agentstore: open: %w", err)
	}

	// Single writer — mirrors app/services/store/pool.go's SQLite pragmas.
	sqlDB.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	} {
		if _, err := sqlDB.ExecContext(ctx, pragma); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("agentstore: pragma (%s): %w", pragma, err)
		}
	}

	return &Store{db: sqlDB}, nil
}

// Close releases the underlying connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// Ping checks database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// withTimeFormat appends the modernc/sqlite "_time_format=sqlite" query param
// (see app/services/store/pool.go for the rationale) after stripping an
// optional "sqlite://" prefix.
func withTimeFormat(dsn string) string {
	dsn = strings.TrimPrefix(dsn, "sqlite://")
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "_time_format=sqlite"
}
