package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtsignatures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type handlerFakeReload struct {
	mu      sync.Mutex
	calls   int
	resp    caddydclient.ReloadResponse
	err     error
	block   chan struct{}
	started chan struct{}
}

func (f *handlerFakeReload) Reload(ctx context.Context, force bool) (caddydclient.ReloadResponse, error) {
	if f.started != nil {
		select {
		case <-f.started:
		default:
			close(f.started)
		}
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return caddydclient.ReloadResponse{}, ctx.Err()
		}
	}
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	return f.resp, f.err
}

type blockingSource struct {
	started chan struct{}
	block   chan struct{}
	fps     []globallogger.Fingerprint
}

func (b *blockingSource) DistinctFingerprints(ctx context.Context) ([]globallogger.Fingerprint, error) {
	if b.started != nil {
		select {
		case <-b.started:
		default:
			close(b.started)
		}
	}
	if b.block != nil {
		select {
		case <-b.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return b.fps, nil
}

type staticSource struct {
	fps []globallogger.Fingerprint
}

func (s staticSource) DistinctFingerprints(context.Context) ([]globallogger.Fingerprint, error) {
	return s.fps, nil
}

func errBodyCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	errObj, _ := body["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	return code
}

func TestMgmtSignatures_ListEmptyNotDuckDB501(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithGlobalLogger(nil).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotEqual(t, "duckdb_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_InvalidCursor400(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures?cursor=cur1.MQ", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "bad_request", errBodyCode(t, rec))
}

func TestMgmtSignatures_DuplicateLivePOST409(t *testing.T) {
	cat := mgmtsignatures.NewMemCatalog()
	svc := mgmtsignatures.New(mgmtsignatures.Deps{Catalog: cat})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()

	body := []byte(`{"kind":"ip","value":"10.0.0.8"}`)
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "conflict", errBodyCode(t, rec))
}

func TestMgmtSignatures_DeleteTombstone204(t *testing.T) {
	cat := mgmtsignatures.NewMemCatalog()
	svc := mgmtsignatures.New(mgmtsignatures.Deps{Catalog: cat})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures", bytes.NewReader([]byte(`{"kind":"ip","value":"10.0.0.7"}`)))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created api.MgmtSignatureDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	path := "/api/v1/mgmt/signatures/" + created.Id.String()
	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodDelete, path, nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code)

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodDelete, path, nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code, "already tombstoned is success")
}

func TestMgmtSignatures_IngestDuckDB501WhenStub(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/ingest", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotImplemented, rec.Code, rec.Body.String())
	assert.Equal(t, "duckdb_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_IngestEmptySource200(t *testing.T) {
	svc := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog: mgmtsignatures.NewMemCatalog(),
		Source:  staticSource{},
	})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/ingest", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var result api.MgmtSignatureIngestResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.EqualValues(t, 0, result.UpsertedCount)
}

func TestMgmtSignatures_IngestOverlap503(t *testing.T) {
	src := &blockingSource{
		started: make(chan struct{}),
		block:   make(chan struct{}),
		fps:     []globallogger.Fingerprint{{Kind: globallogger.KindIP, Value: "10.0.0.3"}},
	}
	svc := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog: mgmtsignatures.NewMemCatalog(),
		Source:  src,
	})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/ingest", nil)
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}()
	<-src.started
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/ingest", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Equal(t, "ingest_in_progress", errBodyCode(t, rec))
	close(src.block)
	wg.Wait()
}

func TestMgmtSignatures_PIIBind403(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_pii_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_ControlBind403(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = true
	cfg.Server.AllowPublicMgmtControl = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures", bytes.NewReader([]byte(`{"kind":"ip","value":"1.1.1.1"}`)))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_control_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_IngestRequiresBothBinds(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = true
	cfg.Server.AllowPublicMgmtControl = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/ingest", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_control_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_StaticIngestPathNotCapturedAsID(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/ingest", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, http.StatusNotImplemented, rec.Code)
	assert.Equal(t, "duckdb_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_ExportEmptySafeNotDuckDB(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithGlobalLogger(nil).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/export", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
	assert.NotEqual(t, "duckdb_required", errBodyCode(t, rec))
	var page api.MgmtSignatureExportPage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	assert.EqualValues(t, 1, page.SchemaVersion)
	assert.Empty(t, page.Data)
}

func TestMgmtSignatures_ExportInvalidCursor400(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/export?cursor=cur1.MQ", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "bad_request", errBodyCode(t, rec))
}

func TestMgmtSignatures_ExportPIIBind403(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/export", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_pii_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_ImportRequiresBothBinds(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = true
	cfg.Server.AllowPublicMgmtControl = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	body := []byte(`{"schema_version":1,"items":[{"kind":"ip","value":"10.0.0.1"}]}`)
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/import", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_control_bind_required", errBodyCode(t, rec))

	cfg.Server.AllowPublicMgmtLogs = false
	cfg.Server.AllowPublicMgmtControl = true
	h = httpapi.New(cfg, zap.NewNop()).Handler()
	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/import", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_pii_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_ImportExportRoundTripAndCaps(t *testing.T) {
	cat := mgmtsignatures.NewMemCatalog()
	svc := mgmtsignatures.New(mgmtsignatures.Deps{Catalog: cat})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()

	createBody := []byte(`{"kind":"ip","value":"203.0.113.77"}`)
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created api.MgmtSignatureDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/"+created.Id.String()+"/export", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var one api.MgmtSignatureExport
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &one))
	assert.EqualValues(t, 1, one.SchemaVersion)
	assert.Equal(t, "203.0.113.77", one.Signature.Value)
	assert.NotContains(t, rec.Body.String(), "GeoLite2")
	assert.NotContains(t, rec.Body.String(), ".mmdb")
	assert.NotContains(t, rec.Body.String(), "secrets/")

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/export?limit=100", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var page api.MgmtSignatureExportPage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)

	importJSON := []byte(`{"schema_version":1,"items":[{"kind":"ip","value":"203.0.113.77"}]}`)
	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/import", bytes.NewReader(importJSON))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/import", bytes.NewReader(importJSON))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list api.MgmtSignatureList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Len(t, list.Data, 1)
}

func TestMgmtSignatures_Import101Items413(t *testing.T) {
	svc := mgmtsignatures.New(mgmtsignatures.Deps{Catalog: mgmtsignatures.NewMemCatalog()})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	var b strings.Builder
	b.WriteString(`{"schema_version":1,"items":[`)
	for i := 0; i < 101; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"kind":"ip","value":"10.9.`)
		b.WriteString(strconv.Itoa(i / 256))
		b.WriteByte('.')
		b.WriteString(strconv.Itoa(i % 256))
		b.WriteString(`"}`)
	}
	b.WriteString(`]}`)
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/import", strings.NewReader(b.String()))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
	assert.Equal(t, "payload_too_large", errBodyCode(t, rec))
}

func TestMgmtSignatures_Import8MiB413(t *testing.T) {
	svc := mgmtsignatures.New(mgmtsignatures.Deps{Catalog: mgmtsignatures.NewMemCatalog()})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	var buf bytes.Buffer
	buf.WriteString(`{"schema_version":1,"items":[{"kind":"ip","value":"`)
	buf.Write(bytes.Repeat([]byte("a"), 8<<20))
	buf.WriteString(`"}]}`)
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/import", bytes.NewReader(buf.Bytes()))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
	assert.Equal(t, "payload_too_large", errBodyCode(t, rec))
}

func TestMgmtSignatures_ImportHandlerCapsBeforeDecode(t *testing.T) {
	raw, err := os.ReadFile("handler_mgmt_signatures.go")
	require.NoError(t, err)
	text := string(raw)
	assert.Contains(t, text, "http.MaxBytesReader(w, r.Body, 8<<20)")
	assert.NotContains(t, text, "maxKcaddyConfigBytes")
}

func TestMgmtSignatures_SourcesListEmptySafe(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/sources", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
}

func TestMgmtSignatures_ApplyControlBindAndMemCatalog(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "signatures", "modules"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "testing", "e2e", "signatures"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "signatures", "modules", "e2e-ip-blacklist.yaml"), []byte(`id: e2e-ip-blacklist
kind: list
target: ip
role: blacklist
source:
  type: file
  path: testing/e2e/signatures/e2e-ip-blacklist.txt
  format: ip_lines
  comment_prefix: "#"
  separator: "\n"
refresh:
  interval: 24h
license: Unlicense
`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "testing", "e2e", "signatures", "e2e-ip-blacklist.txt"), []byte("203.0.113.10\n"), 0o644))

	cat := mgmtsignatures.NewMemCatalog()
	svc := mgmtsignatures.New(mgmtsignatures.Deps{Catalog: cat, Root: root})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/sources/apply", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/sources", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "e2e-ip-blacklist")

	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = true
	cfg.Server.AllowPublicMgmtControl = false
	blocked := httpapi.New(cfg, zap.NewNop()).WithSignatures(svc).Handler()
	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/sources/apply", nil)
	blocked.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_control_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_IngestDoesNotRequireJSONBody(t *testing.T) {
	svc := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog: mgmtsignatures.NewMemCatalog(),
		Source:  staticSource{},
		Now:     func() time.Time { return time.Now().UTC() },
	})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/ingest", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestMgmtSignatures_HoneypotUnconfigured200(t *testing.T) {
	t.Setenv("KCADDY_REDIRECTOR_CONFIG", filepath.Join(t.TempDir(), "missing.yaml"))
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/honeypot", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var st api.MgmtSignatureHoneypotStatus
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &st))
	assert.False(t, st.Configured)
	assert.Nil(t, st.Tailer)
}

func TestMgmtSignatures_HoneypotTailerAfterTick(t *testing.T) {
	logDir := filepath.Join(t.TempDir(), "global-logger")
	require.NoError(t, os.MkdirAll(logDir, 0o750))
	line := `{"transaction":{"timestamp":"2026-08-03T12:00:00Z","client_ip":"203.0.113.9","unique_id":"tx-1","request":{"method":"GET","uri":"/","headers":{"User-Agent":["curl/8"],"Host":["example.com"],"Ja4":["t13d1516h2_8daaf6152771_b0da82dd1658"]}},"response":{"http_status":200}}}` + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "shop.jsonl"), []byte(line), 0o640))

	hp := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog:        mgmtsignatures.NewMemCatalog(),
		TailerLogDir:   logDir,
		TailerDocument: participatingHoneypotDoc(),
		Now:            func() time.Time { return time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC) },
	})
	_, err := hp.TailOnce(context.Background())
	require.NoError(t, err)

	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(hp).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/honeypot", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var st api.MgmtSignatureHoneypotStatus
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &st))
	require.NotNil(t, st.Tailer, rec.Body.String())
	require.NotNil(t, st.Tailer.LastRunAt)
	require.NotEmpty(t, st.Tailer.Cursors)
	assert.Equal(t, "shop", st.Tailer.Cursors[0].Site)
	assert.Greater(t, st.Tailer.Cursors[0].Offset, int64(0))
	assert.False(t, st.Tailer.Cursors[0].UpdatedAt.IsZero())
}

func TestMgmtSignatures_HoneypotPIIBind403(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/honeypot", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_pii_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_MaterializeControlBind403(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = true
	cfg.Server.AllowPublicMgmtControl = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_control_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_MaterializeDatabaseRequired503(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Equal(t, "database_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_MaterializeSuccess200(t *testing.T) {
	rel := &handlerFakeReload{resp: caddydclient.ReloadResponse{OK: true, ConfigSHA256: "abc"}}
	svc := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog:     mgmtsignatures.NewMemCatalog(),
		Reloader:    rel,
		AssetsDir:   t.TempDir(),
		MinInterval: -1,
	})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var st api.MgmtSignatureMaterializeStatus
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &st))
	assert.Equal(t, api.MgmtSignatureMaterializeStatusStateOk, st.State)
}

func TestMgmtSignatures_MaterializeReloadRefused409StatusBody(t *testing.T) {
	rel := &handlerFakeReload{resp: caddydclient.ReloadResponse{OK: false, ErrorSummary: "yaml warnings"}}
	svc := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog:     mgmtsignatures.NewMemCatalog(),
		Reloader:    rel,
		AssetsDir:   t.TempDir(),
		MinInterval: -1,
	})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.NotEqual(t, "reload_refused", errBodyCode(t, rec), "409 must be status body, not Error envelope")
	var st api.MgmtSignatureMaterializeStatus
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &st))
	require.NotNil(t, st.LastError)
	assert.Equal(t, "reload_refused", st.LastError.Code)
	assert.Equal(t, api.MgmtSignatureMaterializeStatusStateError, st.State)
}

func TestMgmtSignatures_MaterializeDaemonUnreachable502(t *testing.T) {
	rel := &handlerFakeReload{err: caddydclient.ErrUnreachable}
	svc := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog:     mgmtsignatures.NewMemCatalog(),
		Reloader:    rel,
		AssetsDir:   t.TempDir(),
		MinInterval: -1,
	})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
	assert.Equal(t, "daemon_unreachable", errBodyCode(t, rec))
}

func TestMgmtSignatures_MaterializeInProgress503(t *testing.T) {
	rel := &handlerFakeReload{
		resp:    caddydclient.ReloadResponse{OK: true},
		block:   make(chan struct{}),
		started: make(chan struct{}),
	}
	svc := mgmtsignatures.New(mgmtsignatures.Deps{
		Catalog:     mgmtsignatures.NewMemCatalog(),
		Reloader:    rel,
		AssetsDir:   t.TempDir(),
		MinInterval: -1,
	})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	done := make(chan struct{})
	go func() {
		defer close(done)
		rec := httptest.NewRecorder()
		req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
		h.ServeHTTP(rec, req)
	}()
	<-rel.started
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Equal(t, "materialize_in_progress", errBodyCode(t, rec))
	close(rel.block)
	<-done
}

func TestMgmtSignatures_MaterializeStatusPIIBind403(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/materialize/status", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_pii_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_EventsPIIBind403(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtLogs = false
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/"+uuid.Must(uuid.NewV7()).String()+"/events", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "mgmt_signatures_pii_bind_required", errBodyCode(t, rec))
}

func TestMgmtSignatures_EventsUnknownID404(t *testing.T) {
	svc := mgmtsignatures.New(mgmtsignatures.Deps{Catalog: mgmtsignatures.NewMemCatalog()})
	h := httpapi.New(teamConfig(t), zap.NewNop()).WithSignatures(svc).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/signatures/"+uuid.Must(uuid.NewV7()).String()+"/events", nil)
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, "not_found", errBodyCode(t, rec))
}

func TestMgmtSignatures_LiteralPathsNotCapturedAsID(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	for _, path := range []string{
		"/api/v1/mgmt/signatures/honeypot",
		"/api/v1/mgmt/signatures/materialize/status",
	} {
		rec := httptest.NewRecorder()
		req := mgmtReq(http.MethodGet, path, nil)
		h.ServeHTTP(rec, req)
		assert.NotEqual(t, http.StatusNotFound, rec.Code, path)
		assert.Equal(t, http.StatusOK, rec.Code, "%s %s", path, rec.Body.String())
	}
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/signatures/materialize", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "database_required", errBodyCode(t, rec))
}

func participatingHoneypotDoc() *caddyconfig.Document {
	hp := caddyconfig.DefaultHoneypotConfig()
	hp.Sites = []string{"shop"}
	return &caddyconfig.Document{
		Honeypot: &hp,
		Sites:    []caddyconfig.SiteConfig{{Sitename: "shop"}},
	}
}
