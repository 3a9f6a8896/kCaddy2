package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	sqliteadapter "github.com/3a9f6a8896/kcaddy2/app/services/store/sqlite"

	gensqlite "github.com/3a9f6a8896/kcaddy2/app/services/store/gensqlite"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite" // registers "sqlite" driver
)

// DB holds the active database connection for whichever engine was opened.
type DB struct {
	driver string
	sqlDB  *sql.DB
	pgPool *pgxpool.Pool // nil for SQLite
	q      gen.Querier
}

// Q returns the engine-agnostic query interface.
func (db *DB) Q() gen.Querier { return db.q }

// Driver returns "postgres" or "sqlite".
func (db *DB) Driver() string { return db.driver }

// Pool returns the pgx pool (only valid when Driver() == "postgres").
func (db *DB) Pool() *pgxpool.Pool { return db.pgPool }

// Open creates a DB from the given DSN.
// DSN prefixes:
//   - postgres:// | postgresql://  → PostgreSQL via pgx
//   - sqlite:// | file: | :memory: → SQLite via modernc.org/sqlite
func Open(ctx context.Context, connString string, maxConns int32) (*DB, error) {
	if isPostgresDSN(connString) {
		return openPostgres(ctx, connString, maxConns)
	}
	if isSQLiteDSN(connString) {
		return openSQLite(ctx, connString)
	}
	return nil, fmt.Errorf("store: unrecognised DSN scheme (want postgres:// or sqlite://): %s", connString)
}

func openPostgres(ctx context.Context, connString string, maxConns int32) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("store: parse pool config: %w", err)
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("store: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: ping: %w", err)
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	return &DB{
		driver: "postgres",
		sqlDB:  sqlDB,
		pgPool: pool,
		q:      gen.New(sqlDB),
	}, nil
}

func openSQLite(ctx context.Context, connString string) (*DB, error) {
	dsn := sqliteDSN(connString)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}

	// Single writer — SQLite doesn't handle concurrent writes well.
	sqlDB.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
	} {
		if _, err := sqlDB.ExecContext(ctx, pragma); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("store: sqlite pragma (%s): %w", pragma, err)
		}
	}

	return &DB{
		driver: "sqlite",
		sqlDB:  sqlDB,
		pgPool: nil,
		q:      sqliteadapter.NewAdapter(gensqlite.New(sqlDB)),
	}, nil
}

// Ping checks DB connectivity.
func (db *DB) Ping(ctx context.Context) error {
	if db.pgPool != nil {
		return db.pgPool.Ping(ctx)
	}
	return db.sqlDB.PingContext(ctx)
}

func (db *DB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	return db.sqlDB.BeginTx(ctx, opts)
}

// Close releases all connections.
func (db *DB) Close() {
	_ = db.sqlDB.Close()
	if db.pgPool != nil {
		db.pgPool.Close()
	}
}

func isPostgresDSN(s string) bool {
	return strings.HasPrefix(s, "postgres://") || strings.HasPrefix(s, "postgresql://")
}

// RequirePostgresDSN returns an error when connString is not a Postgres DSN.
// kcaddy-mgt (the Postgres+River management binary) must refuse to boot
// against SQLite or any other engine — the storage split is hard, not a
// runtime choice. Callers should treat a non-nil error as fatal.
func RequirePostgresDSN(connString string) error {
	if !isPostgresDSN(connString) {
		return fmt.Errorf("store: kcaddy-mgt requires a postgres:// or postgresql:// DSN, got %q", redactDSN(connString))
	}
	return nil
}

// redactDSN strips user:password@ userinfo from a DSN before it can reach a
// log line or error message.
func redactDSN(dsn string) string {
	if idx := strings.Index(dsn, "@"); idx != -1 {
		if schemeEnd := strings.Index(dsn, "://"); schemeEnd != -1 && schemeEnd < idx {
			return dsn[:schemeEnd+3] + "***" + dsn[idx:]
		}
	}
	return dsn
}

func isSQLiteDSN(s string) bool {
	return strings.HasPrefix(s, "sqlite://") || strings.HasPrefix(s, "file:") || s == ":memory:"
}

func sqliteDSN(s string) string {
	if after, ok := strings.CutPrefix(s, "sqlite://"); ok {
		s = after
	}
	// _time_format=sqlite instructs the modernc driver to write time.Time values
	// in "2006-01-02 15:04:05.999999999-07:00" format (its "sqlite" named format),
	// which is also what it parses back — avoiding the t.String() mismatch that
	// makes Scan into *time.Time fail when columns are TEXT.
	sep := "?"
	if strings.Contains(s, "?") {
		sep = "&"
	}
	return s + sep + "_time_format=sqlite"
}
