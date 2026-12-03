//go:build duckdb

package analytics

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/marcboeker/go-duckdb"
)

type duckBackend struct {
	db *sql.DB
}

func (b *duckBackend) close() error {
	if b == nil || b.db == nil {
		return nil
	}
	return b.db.Close()
}

func (b *duckBackend) attachHostSQLite(ctx context.Context, sqlitePath, alias string) error {
	if b == nil || b.db == nil {
		return fmt.Errorf("analytics: store not open")
	}
	if strings.TrimSpace(sqlitePath) == "" {
		return fmt.Errorf("analytics: sqlite path required")
	}
	if !validAttachAlias(alias) {
		return fmt.Errorf("analytics: invalid attach alias %q", alias)
	}
	q := fmt.Sprintf("ATTACH %s AS %s", sqlQuoteLiteral(sqlitePath), alias)
	if _, err := b.db.ExecContext(ctx, q); err != nil {
		return fmt.Errorf("analytics: attach sqlite: %w", err)
	}
	return nil
}

// Open creates (if needed) the analytics DuckDB file and applies scaffold DDL.
func Open(ctx context.Context, path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("analytics: path required")
	}

	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, fmt.Errorf("analytics: duckdb open: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("analytics: duckdb ping: %w", err)
	}

	backend := &duckBackend{db: db}
	if err := ensureSchema(ctx, backend); err != nil {
		_ = backend.close()
		return nil, err
	}

	return &Store{path: path, impl: backend}, nil
}

// OpenDefault resolves the default analytics path then calls Open.
func OpenDefault(ctx context.Context) (*Store, error) {
	path, err := ResolveDefaultPath()
	if err != nil {
		return nil, err
	}
	return Open(ctx, path)
}

// AttachHostSQLite attaches a caddyops SQLite file under alias (e.g. host0).
func (s *Store) AttachHostSQLite(ctx context.Context, sqlitePath, alias string) error {
	if s == nil || s.impl == nil {
		return fmt.Errorf("analytics: store not open")
	}
	return s.impl.attachHostSQLite(ctx, sqlitePath, alias)
}

func ensureSchema(ctx context.Context, b *duckBackend) error {
	for _, stmt := range scaffoldStatements {
		if _, err := b.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("analytics: scaffold ddl: %w", err)
		}
	}
	return nil
}

func validAttachAlias(alias string) bool {
	if alias == "" {
		return false
	}
	for i, r := range alias {
		if i == 0 && r >= '0' && r <= '9' {
			return false
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return false
	}
	return true
}

func sqlQuoteLiteral(path string) string {
	return "'" + strings.ReplaceAll(path, "'", "''") + "'"
}
