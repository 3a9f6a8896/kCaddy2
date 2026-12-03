package analytics_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/analytics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchemaStatements_ContainsPL036Tables(t *testing.T) {
	t.Parallel()
	joined := strings.Join(analytics.SchemaStatements(), "\n")
	for _, table := range []string{"dim_host", "fact_build_runs", "fact_reload_events"} {
		assert.Contains(t, joined, table)
	}
	for _, col := range []string{
		"host_id", "hostname", "first_seen", "last_seen", "deleted_at",
		"build_id", "config_sha256", "ok", "issue_count",
		"reload_id", "rebuilt", "skipped",
	} {
		assert.Contains(t, joined, col)
	}
}

func TestAttachHostSQLiteSQL_DocExample(t *testing.T) {
	t.Parallel()
	sql := analytics.AttachHostSQLiteSQL("/var/lib/kcaddy/caddyops.sqlite", "host0")
	assert.Equal(t, "ATTACH '/var/lib/kcaddy/caddyops.sqlite' AS host0;", sql)
}

func TestResolveDefaultPath_Override(t *testing.T) {
	t.Setenv("KCADDY_ANALYTICS_DB_PATH", filepath.Join(t.TempDir(), "custom.duckdb"))
	p, err := analytics.ResolveDefaultPath()
	require.NoError(t, err)
	assert.Contains(t, p, "custom.duckdb")
}

func TestResolveDefaultPath_AlongsideCaddyOps(t *testing.T) {
	opsPath := filepath.Join(t.TempDir(), "ops.sqlite")
	t.Setenv("KCADDY_ANALYTICS_DB_PATH", "")
	t.Setenv("KCADDY_OPS_DB_PATH", opsPath)
	p, err := analytics.ResolveDefaultPath()
	require.NoError(t, err)
	assert.Contains(t, p, "analytics.duckdb")
	assert.Equal(t, filepath.Dir(p), filepath.Dir(opsPath))
}

func TestDefaultCaddyOpsSQLitePath(t *testing.T) {
	t.Setenv("KCADDY_OPS_DB_PATH", filepath.Join(t.TempDir(), "caddyops.sqlite"))
	p, err := analytics.DefaultCaddyOpsSQLitePath()
	require.NoError(t, err)
	assert.Contains(t, p, "caddyops.sqlite")
}

func TestStore_CloseNilSafe(t *testing.T) {
	t.Parallel()
	var store *analytics.Store
	require.NoError(t, store.Close())
}
