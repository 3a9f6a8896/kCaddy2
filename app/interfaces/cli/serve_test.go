package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const sqliteConfigYAML = `
auth_mode: team
server:
  host: "127.0.0.1"
  port: 8080
  transport: "http"
  ssl_mode: "none"
  global_rps: 500
security:
  lockout_threshold: 5
  rate_limit_rps: 100
  password_policy:
    min_length: 12
    min_character_classes: 3
    min_strength_score: 3
log:
  level: info
observability:
  metrics:
    enabled: true
    path: "/metrics"
database:
  url: "sqlite://file.db"
  max_conns: 10
  migrate_on_start: false
`

// TestServe_refusesNonPostgresDSN asserts AC2: kcaddy-mgt refuses
// (fatally, i.e. RunE returns a non-nil error mapped to exit 1 by Execute)
// to boot serve against a non-Postgres DSN.
func TestServe_refusesNonPostgresDSN(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(sqliteConfigYAML), 0o644))

	cmd := newTestRoot(t)

	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"mgt", "serve", "--config", cfgPath})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "postgres")
}

// TestWarnMgmtBindEscapes asserts mgt boot emits a process-level
// (Go) WARN log — not just the Docker entrypoint's shell-level echo — for
// each deliberate authless-mgmt escape in effect at boot.
func TestWarnMgmtBindEscapes(t *testing.T) {
	t.Run("loopback host, no public logs: no WARN", func(t *testing.T) {
		core, logs := observer.New(zap.WarnLevel)
		warnMgmtBindEscapes(zap.New(core), "127.0.0.1", false, false)
		assert.Equal(t, 0, logs.Len())
	})

	t.Run("non-loopback host (D072 escape): WARN logged", func(t *testing.T) {
		core, logs := observer.New(zap.WarnLevel)
		warnMgmtBindEscapes(zap.New(core), "0.0.0.0", false, false)

		entries := logs.All()
		require.Len(t, entries, 1)
		assert.Equal(t, zapcore.WarnLevel, entries[0].Level)
		assert.Contains(t, entries[0].Message, "D072")
		assert.Contains(t, entries[0].Message, "non-loopback")
	})

	t.Run("allow_public_mgmt_logs (D078 escape): WARN logged", func(t *testing.T) {
		core, logs := observer.New(zap.WarnLevel)
		warnMgmtBindEscapes(zap.New(core), "127.0.0.1", true, false)

		entries := logs.All()
		require.Len(t, entries, 1)
		assert.Equal(t, zapcore.WarnLevel, entries[0].Level)
		assert.Contains(t, entries[0].Message, "D078")
		assert.Contains(t, entries[0].Message, "allow_public_mgmt_logs")
		assert.Contains(t, entries[0].Message, "signatures")
	})

	t.Run("allow_public_mgmt_control (PL-056 escape): WARN logged", func(t *testing.T) {
		core, logs := observer.New(zap.WarnLevel)
		warnMgmtBindEscapes(zap.New(core), "127.0.0.1", false, true)

		entries := logs.All()
		require.Len(t, entries, 1)
		assert.Contains(t, entries[0].Message, "allow_public_mgmt_control")
		assert.Contains(t, entries[0].Message, "signatures")
	})

	t.Run("both log escapes: two WARNs logged", func(t *testing.T) {
		core, logs := observer.New(zap.WarnLevel)
		warnMgmtBindEscapes(zap.New(core), "0.0.0.0", true, false)
		assert.Equal(t, 2, logs.Len())
	})

	t.Run("nil logger: no panic", func(t *testing.T) {
		assert.NotPanics(t, func() {
			warnMgmtBindEscapes(nil, "0.0.0.0", true, true)
		})
	})
}
