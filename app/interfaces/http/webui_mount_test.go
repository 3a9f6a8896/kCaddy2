package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestSPAServesIndexWithoutShadowingAPI(t *testing.T) {
	cfg, err := config.Parse(mustDefaultYAML(t))
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())

	srv := httpapi.New(cfg, zap.NewNop())
	h := srv.Handler()

	t.Run("root_spa", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, strings.ToLower(rec.Body.String()), "kcaddy")
		assert.Contains(t, rec.Body.String(), "<!doctype html>")
	})

	t.Run("healthz_not_spa", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"status":"ok"`)
	})

	t.Run("api_mgmt_not_spa", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := mgmtReq(http.MethodGet, "/api/v1/mgmt/dashboard/stats", nil)
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
		assert.NotContains(t, rec.Body.String(), "Console UI stub")
	})
}

func mustDefaultYAML(t *testing.T) []byte {
	t.Helper()
	// Load embedded default via Parse of known-good snippet matching default.yaml essentials.
	return []byte(`auth_mode: team
server:
  host: "127.0.0.1"
  port: 7770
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
    enabled: false
    path: "/metrics"
database:
  max_conns: 10
  migrate_on_start: false
portal:
  bind: "127.0.0.1:9080"
`)
}
