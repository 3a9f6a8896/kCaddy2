package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func teamConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Parse(config.DefaultYAML())
	require.NoError(t, err)
	cfg.AuthMode = config.AuthModeTeam
	return cfg
}

func TestMgmtStub_UnauthenticatedDashboardStatsNot401(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/dashboard/stats", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	for _, key := range []string{
		"sites_total", "requests_total", "waf_hits_total",
		"log_files_total", "log_bytes", "cpu_percent", "mem_bytes",
		"processes_total", "processes_running", "updated_at",
	} {
		assert.Contains(t, body, key)
	}
	assert.NotEmpty(t, body["updated_at"])
}

func TestMgmtDashboardStats_PublicBindStill200(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/dashboard/stats", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotEqual(t, http.StatusForbidden, rec.Code)
}

func TestMgmtDashboardStats_NilLoggerStill200(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithGlobalLogger(nil).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/dashboard/stats", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Nil(t, body["requests_total"])
	assert.Nil(t, body["waf_hits_total"])
	assert.NotEmpty(t, body["updated_at"])
}

func TestMgmtStub_ControlReloadIsSideEffectFree501(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/config/control/reload", nil)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	// Live handler: 502 when daemon unreachable (no caddyd.sock in test).
	assert.Contains(t, []int{http.StatusBadGateway, http.StatusForbidden}, rec.Code)
}

func TestMgmtConfig_GetKcaddyOK(t *testing.T) {
	root := t.TempDir()
	t.Setenv("KCADDY_ROOT", root)
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	content := `paths:
  root: ` + root + `
  www: www
helpers:
  headers:
    default:
      set:
        - "Server: nginx"
  filters:
    block_bots:
      type: blacklist
      kind: ua
      list:
        - "curl"
  matchers: {}
`
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))
	t.Setenv("KCADDY_REDIRECTOR_CONFIG", cfgPath)

	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)

	h := httpapi.NewWithMgmt(teamConfig(t), zap.NewNop(), svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/config/kcaddy", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestMgmtConfig_CSFRRejectsForeignHost(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/config/kcaddy", nil)
	req.Host = "evil.example:7770"
	req.Header.Set("Origin", "http://evil.example:7770")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestMgmtCSRF_NattedLoopbackHostOriginAllowed(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()

	cases := []struct {
		name   string
		host   string
		origin string
	}{
		{name: "cloud-natted-ipv4", host: "127.0.0.1:38535", origin: "http://127.0.0.1:38535"},
		{name: "proxy-rewrites-host-keeps-natted-origin", host: "127.0.0.1:7770", origin: "http://127.0.0.1:38535"},
		{name: "localhost-any-port", host: "localhost:9999", origin: "http://localhost:9999"},
		{name: "ipv6-loopback-any-port", host: "[::1]:12345", origin: "http://[::1]:12345"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := mgmtReq(http.MethodGet, "/api/v1/mgmt/dashboard/stats", nil)
			req.Host = tc.host
			req.Header.Set("Origin", tc.origin)
			h.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		})
	}
}

func TestMgmtCSRF_RejectsForeignOriginOnLoopbackHost(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/dashboard/stats", nil)
	req.Host = "127.0.0.1:7770"
	req.Header.Set("Origin", "http://evil.example:7770")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestMgmtCSRF_RejectsNonLoopbackIPHost(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/dashboard/stats", nil)
	req.Host = "8.8.8.8:7770"
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestMgmtConfig_ControlUnreachable502(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)

	h := httpapi.NewWithMgmt(teamConfig(t), zap.NewNop(), svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/config/control/reload", nil)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadGateway, rec.Code)
}

func TestMgmtConfig_WriteBlockedOnPublicBindWithoutEscape(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtControl = false

	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)

	h := httpapi.NewWithMgmt(cfg, zap.NewNop(), svc).Handler()

	// GET allowed (read escape bind is separate from control gate — read still works on loopback Host header)
	rec := httptest.NewRecorder()
	getReq := mgmtReq(http.MethodGet, "/api/v1/mgmt/config/kcaddy", nil)
	h.ServeHTTP(rec, getReq)
	assert.Equal(t, http.StatusOK, rec.Code)

	payload, _ := json.Marshal(map[string]string{"content": "paths:\n  root: /x\n"})
	rec = httptest.NewRecorder()
	putReq := mgmtReq(http.MethodPut, "/api/v1/mgmt/config/kcaddy", bytes.NewReader(payload))
	putReq.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, putReq)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestMgmtConfig_AuditOnWrite(t *testing.T) {
	root := t.TempDir()
	t.Setenv("KCADDY_ROOT", root)
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	content := `paths:
  root: ` + root + `
  www: www
helpers:
  headers:
    default:
      set:
        - "Server: nginx"
  filters:
    block_bots:
      type: blacklist
      kind: ua
      list:
        - "curl"
  matchers: {}
`

	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)

	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	h := httpapi.NewWithMgmt(teamConfig(t), logger, svc).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPut, "/api/v1/mgmt/config/kcaddy", bytes.NewReader([]byte(`{"content":`+strconv.Quote(content)+`}`)))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	found := false
	for _, e := range logs.All() {
		if e.Message == "mgmt audit" && e.ContextMap()["action"] == "config_write" {
			found = true
		}
	}
	assert.True(t, found, "expected mgmt audit log for config_write")
}

func TestMgmtLive_Wizard(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/wizard/draft", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var draft map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &draft))
	require.Contains(t, draft, "sections")

	body, _ := json.Marshal(draft)
	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodPut, "/api/v1/mgmt/wizard/draft", bytes.NewReader(body))
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	for _, gone := range []string{"/api/v1/mgmt/wizard/templates", "/api/v1/mgmt/wizard/packages"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, mgmtReq(http.MethodGet, gone, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, gone)
	}
}

func TestMgmtStub_InventoryRegistered(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	paths := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/api/v1/mgmt/config/kcaddy", http.StatusOK},
		{http.MethodPut, "/api/v1/mgmt/config/kcaddy", http.StatusBadRequest},
		{http.MethodGet, "/api/v1/mgmt/config/processes", http.StatusBadGateway},
		{http.MethodGet, "/api/v1/mgmt/files", http.StatusBadRequest},         // live wrapper; root required
		{http.MethodGet, "/api/v1/mgmt/files/content", http.StatusBadRequest}, // live wrapper; root required
		{http.MethodGet, "/api/v1/mgmt/signatures", http.StatusOK},
	}
	for _, tc := range paths {
		rec := httptest.NewRecorder()
		req := mgmtReq(tc.method, tc.path, nil)
		if tc.method == http.MethodPut {
			req.Header.Set("Content-Type", "application/json")
		}
		h.ServeHTTP(rec, req)
		assert.Equal(t, tc.want, rec.Code, "%s %s", tc.method, tc.path)
	}
}

func TestMgmtFiles_LiveRoutesNot501(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithMgmtFiles(svc).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/files?root=config&path=", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodGet, "/api/v1/mgmt/files/content?root=config&path=config/notes.txt", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestMgmtFiles_TraversalPayloadRejected(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithMgmtFiles(svc).Handler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/mgmt/files?root=config&path=..%2Fetc", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
	assert.True(t, rec.Code == http.StatusBadRequest || rec.Code == http.StatusForbidden,
		"traversal must be 400 or 403, got %d", rec.Code)
}

func TestMgmtStub_AuthRoutesStillPresent(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotFound, rec.Code)
}

func TestMgmtLogs_AnonymousListEmpty200(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs", nil)
	h.ServeHTTP(rec, req)

	assert.NotEqual(t, http.StatusUnauthorized, rec.Code)
	// Live GET (w != nil): duckdb-less builds return 501; duckdb builds return empty 200.
	if rec.Code == http.StatusNotImplemented {
		var body map[string]any
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
		errObj, _ := body["error"].(map[string]any)
		assert.Equal(t, "duckdb_required", errObj["code"])
		return
	}
	assert.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		Data       []any   `json:"data"`
		NextCursor *string `json:"next_cursor"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	assert.Empty(t, body.Data)
	assert.Nil(t, body.NextCursor)
}

func TestMgmtLogs_GetDetail404(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	id := uuid.Must(uuid.NewV7()).String()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs/"+id, nil)
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotImplemented {
		t.Skip("duckdb tag not enabled in this build")
	}
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestMgmtLogs_DeleteSingle204NoOp(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	probe := filepath.Join(t.TempDir(), "side-effect-probe")
	require.NoError(t, os.WriteFile(probe, []byte("before"), 0o600))
	before, err := os.ReadFile(probe)
	require.NoError(t, err)

	id := uuid.Must(uuid.NewV7()).String()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodDelete, "/api/v1/mgmt/logs/"+id, nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Body.Bytes())

	after, err := os.ReadFile(probe)
	require.NoError(t, err)
	assert.Equal(t, before, after, "DELETE must not mutate disk")
}

func TestMgmtLogs_DeleteBulkDeletedCountZero(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	probe := filepath.Join(t.TempDir(), "side-effect-probe")
	require.NoError(t, os.WriteFile(probe, []byte("before"), 0o600))
	before, err := os.ReadFile(probe)
	require.NoError(t, err)

	payload, err := json.Marshal(map[string]any{
		"ids": []string{
			uuid.Must(uuid.NewV7()).String(),
			uuid.Must(uuid.NewV7()).String(),
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodDelete, "/api/v1/mgmt/logs", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)

	var body struct {
		DeletedCount int `json:"deleted_count"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	assert.Equal(t, 0, body.DeletedCount, "empty store must never echo accepted-id count")

	after, err := os.ReadFile(probe)
	require.NoError(t, err)
	assert.Equal(t, before, after, "bulk DELETE must not mutate disk")
}

func TestMgmtSignatures_ChiLiteralsBeforeSignatureID(t *testing.T) {
	raw, err := os.ReadFile("mgmt_routes.go")
	require.NoError(t, err)
	text := string(raw)
	needles := []string{
		`r.Get("/signatures/honeypot"`,
		`r.Post("/signatures/materialize"`,
		`r.Get("/signatures/materialize/status"`,
		`r.Get("/signatures/{signatureId}/events"`,
		`r.Get("/signatures/{signatureId}", w.GetMgmtSignature)`,
	}
	prev := -1
	for _, n := range needles {
		idx := strings.Index(text, n)
		require.GreaterOrEqualf(t, idx, 0, "route %s must be registered", n)
		assert.Greaterf(t, idx, prev, "%s must be registered after the previous literal", n)
		prev = idx
	}
}
