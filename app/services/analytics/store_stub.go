//go:build !duckdb

package analytics

import (
	"context"
	"fmt"
)

// Open is unavailable in default (non-CGO) builds. Use -tags duckdb to compile DuckDB support.
func Open(ctx context.Context, path string) (*Store, error) {
	_ = ctx
	if path == "" {
		return nil, fmt.Errorf("analytics: path required")
	}
	return nil, ErrNotBuilt
}

// OpenDefault resolves the default analytics path then calls Open.
func OpenDefault(ctx context.Context) (*Store, error) {
	path, err := ResolveDefaultPath()
	if err != nil {
		return nil, err
	}
	return Open(ctx, path)
}

// AttachHostSQLite attaches a caddyops SQLite file under alias (requires -tags duckdb).
func (s *Store) AttachHostSQLite(ctx context.Context, sqlitePath, alias string) error {
	if s == nil || s.impl == nil {
		return ErrNotBuilt
	}
	return s.impl.attachHostSQLite(ctx, sqlitePath, alias)
}
