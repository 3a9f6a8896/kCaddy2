package analytics

import (
	"context"
	"errors"
)

// ErrNotBuilt is returned when Open is called without the duckdb build tag.
var ErrNotBuilt = errors.New("analytics: DuckDB support not compiled in (build with -tags duckdb and CGO_ENABLED=1)")

// Store wraps a DuckDB connection for fleet analytics scaffold.
type Store struct {
	path string
	impl storeBackend
}

// Path returns the filesystem path of the opened analytics database.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Close releases the underlying database connection when DuckDB is compiled in.
func (s *Store) Close() error {
	if s == nil || s.impl == nil {
		return nil
	}
	return s.impl.close()
}

type storeBackend interface {
	close() error
	attachHostSQLite(ctx context.Context, sqlitePath, alias string) error
}
