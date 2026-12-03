//go:build duckdb

package analytics_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/analytics"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyops"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_DuckDBCreatesScaffoldTables(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "analytics.duckdb")
	store, err := analytics.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	db, err := sql.Open("duckdb", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	for _, table := range []string{"dim_host", "fact_build_runs", "fact_reload_events"} {
		var name string
		err := db.QueryRow(
			`SELECT table_name FROM information_schema.tables WHERE table_name = ?`,
			table,
		).Scan(&name)
		require.NoError(t, err, "table %s", table)
		assert.Equal(t, table, name)
	}
}

func TestOpen_AttachCaddyOpsSQLite(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	opsPath := filepath.Join(t.TempDir(), "caddyops.sqlite")
	_, err := caddyops.Open(ctx, opsPath)
	require.NoError(t, err)

	analyticsPath := filepath.Join(t.TempDir(), "analytics.duckdb")
	store, err := analytics.Open(ctx, analyticsPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	require.NoError(t, store.AttachHostSQLite(ctx, opsPath, "host0"))
}
