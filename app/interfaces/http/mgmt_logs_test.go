package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func writeAuditFixture(t *testing.T, dir, name, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o640))
}

func sampleAuditLine(ts, method, path, ua, ip, cookie string) string {
	return `{"transaction":{"client_ip":"` + ip + `","timestamp":"` + ts + `","unique_id":"tx-1","request":{"method":"` + method + `","uri":"` + path + `","headers":{"User-Agent":["` + ua + `"],"Cookie":["` + cookie + `"],"Host":["example.com"],"Authorization":["Bearer secret"]}},"response":{"status":200}}}`
}

func TestMgmtLogs_ListAnonymous200WithFixture(t *testing.T) {
	dir := t.TempDir()
	gl := filepath.Join(dir, "global-logger")
	ts := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	writeAuditFixture(t, gl, "site-alpha.jsonl", sampleAuditLine(ts, "GET", "/login?x=1", "TestUA", "1.2.3.4", "session=abc")+"\n")

	svc := globallogger.New(
		globallogger.WithLogDir(gl),
		globallogger.WithSiteIndex(globallogger.SiteIndex{"site-alpha": "edge"}),
	)
	cfg := teamConfig(t)
	h := httpapi.New(cfg, zap.NewNop()).WithGlobalLogger(svc).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs?limit=100", nil)
	h.ServeHTTP(rec, req)

	if rec.Code == http.StatusNotImplemented {
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if errObj, ok := body["error"].(map[string]any); ok && errObj["code"] == "duckdb_required" {
			t.Skip("duckdb tag not enabled in this build")
		}
	}
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var page map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	data, _ := page["data"].([]any)
	require.Len(t, data, 1)
	row, _ := data[0].(map[string]any)
	assert.Equal(t, "GET", row["method"])
	assert.Equal(t, "/login", row["path"])
	assert.Equal(t, "site-alpha", row["site"])
	assert.Equal(t, "edge", row["site_group"])
	assert.Nil(t, row["headers"], "list rows omit full bodies/headers")
	_, err := uuid.Parse(row["id"].(string))
	require.NoError(t, err, "union MgmtLog.id must be UUID")

	sourceFiles, _ := page["source_files"].(map[string]any)
	require.NotEmpty(t, sourceFiles, "every list response carries source_files (D083)")
	assert.EqualValues(t, 1, sourceFiles["audit"])
	assert.EqualValues(t, 0, sourceFiles["waf"])
}

func TestMgmtLogs_SourceFilesDualCountsIndependentOfStreamFilter(t *testing.T) {
	dir := t.TempDir()
	gl := filepath.Join(dir, "global-logger")
	ts := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	writeAuditFixture(t, gl, "site-alpha.jsonl", sampleAuditLine(ts, "GET", "/a", "UA", "1.1.1.1", "c")+"\n")
	writeAuditFixture(t, gl, "site-beta.jsonl", sampleAuditLine(ts, "GET", "/b", "UA", "2.2.2.2", "c")+"\n")
	writeAuditFixture(t, gl, "site-alpha.waf.jsonl", `{"id":"01H","ts":"`+ts+`","site":"site-alpha","audit_offset":0,"rule_id":"942100","method":"GET","uri":"/a","remote_ip":"1.1.1.1"}`+"\n")

	svc := globallogger.New(globallogger.WithLogDir(gl))
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithGlobalLogger(svc).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs?stream=waf", nil)
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotImplemented {
		t.Skip("duckdb tag not enabled in this build")
	}
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var page map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	data, _ := page["data"].([]any)
	require.Len(t, data, 1, "stream=waf page returns only the waf row")

	sourceFiles, _ := page["source_files"].(map[string]any)
	require.NotEmpty(t, sourceFiles)
	assert.EqualValues(t, 2, sourceFiles["audit"], "whole-directory count, not scoped to stream=waf page")
	assert.EqualValues(t, 1, sourceFiles["waf"])
	assert.EqualValues(t, 3, sourceFiles["total"])
	assert.Equal(t, true, sourceFiles["directory_exists"])
	assert.Equal(t, "directory", sourceFiles["scope"])
}

func TestMgmtLogs_SourceFilesMissingDirZerosWithWarning(t *testing.T) {
	dir := t.TempDir()
	gl := filepath.Join(dir, "missing", "global-logger")
	svc := globallogger.New(globallogger.WithLogDir(gl))
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithGlobalLogger(svc).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs", nil)
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotImplemented {
		t.Skip("duckdb tag not enabled in this build")
	}
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var page map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	assert.NotNil(t, page["warning"])
	sourceFiles, _ := page["source_files"].(map[string]any)
	require.NotEmpty(t, sourceFiles)
	assert.EqualValues(t, 0, sourceFiles["audit"])
	assert.EqualValues(t, 0, sourceFiles["waf"])
	assert.Equal(t, false, sourceFiles["directory_exists"])
}

func TestMgmtLogs_DetailByIDRedactsSecrets(t *testing.T) {
	dir := t.TempDir()
	gl := filepath.Join(dir, "global-logger")
	ts := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	writeAuditFixture(t, gl, "site-alpha.jsonl", sampleAuditLine(ts, "POST", "/api", "UA", "9.9.9.9", "sid=1")+"\n")

	svc := globallogger.New(globallogger.WithLogDir(gl), globallogger.WithSiteIndex(globallogger.SiteIndex{"site-alpha": "edge"}))
	cfg := teamConfig(t)
	h := httpapi.New(cfg, zap.NewNop()).WithGlobalLogger(svc).Handler()

	listRec := httptest.NewRecorder()
	listReq := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs", nil)
	h.ServeHTTP(listRec, listReq)
	if listRec.Code == http.StatusNotImplemented {
		t.Skip("duckdb tag not enabled in this build")
	}
	require.Equal(t, http.StatusOK, listRec.Code)
	var page map[string]any
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &page))
	data := page["data"].([]any)
	require.NotEmpty(t, data)
	id, _ := data[0].(map[string]any)["id"].(string)
	require.NotEmpty(t, id)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs/"+id, nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var detail map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	headers, _ := detail["headers"].([]any)
	require.NotEmpty(t, headers)
	got := map[string]string{}
	for _, h := range headers {
		entry, _ := h.(map[string]any)
		name, _ := entry["name"].(string)
		value, _ := entry["value"].(string)
		got[name] = value
	}
	assert.Equal(t, "[REDACTED]", got["Cookie"])
	assert.Equal(t, "[REDACTED]", got["Authorization"])
	assert.Equal(t, false, detail["ja4_overridden"], "required default false")
}

func TestMgmtLogs_DetailOverrideEmptyJA4AndListOmitsChrome(t *testing.T) {
	dir := t.TempDir()
	gl := filepath.Join(dir, "global-logger")
	ts := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	line := `{"transaction":{"client_ip":"1.2.3.4","timestamp":"` + ts + `","unique_id":"tx-ov","variables":{"ja4_fingerprint":"LOCAL_TX"},"request":{"method":"GET","uri":"/login","headers":{"User-Agent":["UA"],"Host":["example.com"],"Ja4":[""],"Ja4h":["ge11_x"],"X-KCaddy-Ja4-Overridden":["true"],"X-KCaddy-Ja4-Override-Header":["CloudFront-Viewer-JA4-Fingerprint"]}},"response":{"status":200}}}`
	writeAuditFixture(t, gl, "site-alpha.jsonl", line+"\n")

	svc := globallogger.New(globallogger.WithLogDir(gl), globallogger.WithSiteIndex(globallogger.SiteIndex{"site-alpha": "edge"}))
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithGlobalLogger(svc).Handler()

	listRec := httptest.NewRecorder()
	listReq := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs", nil)
	h.ServeHTTP(listRec, listReq)
	if listRec.Code == http.StatusNotImplemented {
		t.Skip("duckdb tag not enabled in this build")
	}
	require.Equal(t, http.StatusOK, listRec.Code, listRec.Body.String())
	var page map[string]any
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &page))
	row := page["data"].([]any)[0].(map[string]any)
	_, hasJa4h := row["ja4h"]
	_, hasOverridden := row["ja4_overridden"]
	_, hasOverrideHdr := row["ja4_override_header"]
	assert.False(t, hasJa4h, "list omits ja4h")
	assert.False(t, hasOverridden, "list omits ja4_overridden")
	assert.False(t, hasOverrideHdr, "list omits ja4_override_header")
	id := row["id"].(string)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs/"+id, nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var detail map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	assert.Equal(t, true, detail["ja4_overridden"])
	assert.Equal(t, "CloudFront-Viewer-JA4-Fingerprint", detail["ja4_override_header"])
	assert.Equal(t, "ge11_x", detail["ja4h"])
	ja4, hasJA4 := detail["ja4"]
	if hasJA4 {
		assert.True(t, ja4 == nil || ja4 == "", "overridden empty ja4 must not resurrect TX")
	}
	headers, _ := detail["headers"].([]any)
	got := map[string]string{}
	for _, h := range headers {
		entry, _ := h.(map[string]any)
		got[entry["name"].(string)] = entry["value"].(string)
	}
	_, hasSynth1 := got["X-KCaddy-Ja4-Overridden"]
	_, hasSynth2 := got["X-KCaddy-Ja4-Override-Header"]
	assert.False(t, hasSynth1)
	assert.False(t, hasSynth2)
	_, hasJa4Hdr := got["Ja4"]
	assert.True(t, hasJa4Hdr)
}

func TestMgmtLogs_GroupFilter(t *testing.T) {
	dir := t.TempDir()
	gl := filepath.Join(dir, "global-logger")
	ts := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	writeAuditFixture(t, gl, "site-alpha.jsonl", sampleAuditLine(ts, "GET", "/a", "UA", "1.1.1.1", "c")+"\n")
	writeAuditFixture(t, gl, "site-beta.jsonl", sampleAuditLine(ts, "GET", "/b", "UA", "2.2.2.2", "c")+"\n")

	svc := globallogger.New(globallogger.WithLogDir(gl), globallogger.WithSiteIndex(globallogger.SiteIndex{
		"site-alpha": "edge",
		"site-beta":  "core",
	}))
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithGlobalLogger(svc).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs?group=edge", nil)
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotImplemented {
		t.Skip("duckdb tag not enabled in this build")
	}
	require.Equal(t, http.StatusOK, rec.Code)
	var page map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	data := page["data"].([]any)
	require.Len(t, data, 1)
	assert.Equal(t, "site-alpha", data[0].(map[string]any)["site"])
}

func TestMgmtLogs_PublicBindOffBlocksBodies(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = false

	dir := t.TempDir()
	gl := filepath.Join(dir, "global-logger")
	ts := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	writeAuditFixture(t, gl, "site-alpha.jsonl", sampleAuditLine(ts, "GET", "/", "UA", "1.1.1.1", "c")+"\n")
	svc := globallogger.New(globallogger.WithLogDir(gl))

	h := httpapi.New(cfg, zap.NewNop()).WithGlobalLogger(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	errObj := body["error"].(map[string]any)
	assert.Equal(t, "mgmt_logs_public_bind_required", errObj["code"])
}

func TestMgmtLogs_PublicBindEscapeAllows(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = true

	dir := t.TempDir()
	gl := filepath.Join(dir, "global-logger")
	ts := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	writeAuditFixture(t, gl, "site-alpha.jsonl", sampleAuditLine(ts, "GET", "/", "UA", "1.1.1.1", "c")+"\n")
	svc := globallogger.New(globallogger.WithLogDir(gl))

	h := httpapi.New(cfg, zap.NewNop()).WithGlobalLogger(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/logs", nil)
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotImplemented {
		t.Skip("duckdb tag not enabled in this build")
	}
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestMgmtStub_SignaturesListIsLiveNot501(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/mgmt/signatures", nil)
	req.Host = "127.0.0.1:7770"
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestConfig_MgmtLogsBindGate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		host   string
		allow  bool
		expect bool
	}{
		{"loopback default", "127.0.0.1", false, true},
		{"localhost", "localhost", false, true},
		{"public blocked", "0.0.0.0", false, false},
		{"public escape", "0.0.0.0", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse(config.DefaultYAML())
			require.NoError(t, err)
			cfg.Server.Host = tc.host
			cfg.Server.AllowPublicMgmtLogs = tc.allow
			assert.Equal(t, tc.expect, cfg.MgmtLogsBindAllowsLiveBodies())
		})
	}
}

func TestConfig_MgmtControlBindGate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		host   string
		allow  bool
		expect bool
	}{
		{"loopback default", "127.0.0.1", false, true},
		{"public blocked", "0.0.0.0", false, false},
		{"public escape", "0.0.0.0", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse(config.DefaultYAML())
			require.NoError(t, err)
			cfg.Server.Host = tc.host
			cfg.Server.AllowPublicMgmtControl = tc.allow
			assert.Equal(t, tc.expect, cfg.MgmtControlBindAllows())
		})
	}
}
