// Package caddyops is kcaddyd's GORM SQLite ops store: daemon instances,
// build runs, reload events, control audit, effective-config snapshots.
// Separate file from agentstore; never touches mgt Postgres. Soft-delete only.
package caddyops

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	_ "modernc.org/sqlite" // pure-Go driver via Dialector.DriverName
)

// Store wraps the GORM connection for caddyops SQLite.
type Store struct {
	db *gorm.DB
}

// Open migrates (goose, versioned) then opens a GORM handle at path.
// path may be a bare file path or sqlite URI. Does not call AutoMigrate.
func Open(ctx context.Context, path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("caddyops: path required")
	}
	if err := Migrate(ctx, path); err != nil {
		return nil, err
	}

	db, err := gorm.Open(sqlite.Dialector{
		DriverName: "sqlite",
		DSN:        withTimeFormat(path),
	}, &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		return nil, fmt.Errorf("caddyops: gorm open: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("caddyops: sql db: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	} {
		if _, err := sqlDB.ExecContext(ctx, pragma); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("caddyops: pragma (%s): %w", pragma, err)
		}
	}

	return &Store{db: db}, nil
}

// OpenDefault resolves the runtime data-dir path and opens the store.
func OpenDefault(ctx context.Context) (*Store, error) {
	path, err := ResolveDefaultPath()
	if err != nil {
		return nil, err
	}
	return Open(ctx, path)
}

// Close releases the underlying connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// DB exposes the GORM handle for advanced callers/tests.
func (s *Store) DB() *gorm.DB {
	if s == nil {
		return nil
	}
	return s.db
}

// withTimeFormat appends modernc/sqlite "_time_format=sqlite" after stripping
// an optional "sqlite://" prefix (mirrors agentstore).
func withTimeFormat(dsn string) string {
	dsn = strings.TrimPrefix(dsn, "sqlite://")
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "_time_format=sqlite"
}
