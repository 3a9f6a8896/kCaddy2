package store_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGoose00017_UpDownHoneypot runs goose up/down/up on a throwaway Postgres,
// then proves Down refuses while origin=honeypot rows exist.
// Skip unless KCADDY_TEST_DATABASE_URL is set (CI / ephemeral docker).
func TestGoose00017_UpDownHoneypot(t *testing.T) {
	dsn := os.Getenv("KCADDY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("KCADDY_TEST_DATABASE_URL not set")
	}

	ctx := context.Background()
	goose.SetBaseFS(nil)
	require.NoError(t, goose.SetDialect("postgres"))
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	if err := db.PingContext(ctx); err != nil {
		t.Skipf("KCADDY_TEST_DATABASE_URL not reachable: %v", err)
	}

	dir := "migrations/pg"
	require.NoError(t, goose.UpContext(ctx, db, dir), "goose up")
	require.NoError(t, goose.DownContext(ctx, db, dir), "goose down with no honeypot rows")
	require.NoError(t, goose.UpContext(ctx, db, dir), "goose up after empty down")

	id := uuid.Must(uuid.NewV7())
	value := "TestHoneypotUA/" + id.String()
	res, err := db.ExecContext(ctx, `
INSERT INTO signatures (
  id, kind, value, verdict, mode, origin,
  first_seen_at, last_seen_at, created_at, updated_at
) VALUES (
  $1,
  'ua', $2, 'bad', 'detect_only', 'honeypot',
  TIMESTAMPTZ '2026-01-01 00:00:00+00',
  TIMESTAMPTZ '2026-01-01 00:00:00+00',
  TIMESTAMPTZ '2026-01-01 00:00:00+00',
  TIMESTAMPTZ '2026-01-01 00:00:00+00'
)`, id, value)
	require.NoError(t, err, "INSERT origin=honeypot")
	n, err := res.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, n, "INSERT origin=honeypot rows")
	t.Logf("INSERT origin=honeypot id=%s rows=%d", id, n)

	err = goose.DownContext(ctx, db, dir)
	require.Error(t, err, "goose down must refuse while honeypot rows exist")
	t.Logf("goose down with honeypot rows: %v", err)
	assert.Contains(t, err.Error(), "honeypot")

	_, err = db.ExecContext(ctx, `UPDATE signatures SET origin = 'manual' WHERE origin = 'honeypot'`)
	require.NoError(t, err, "rewrite origin so Down guard is empty")
	require.NoError(t, goose.DownContext(ctx, db, dir), "goose down after honeypot origin rewritten")
}
