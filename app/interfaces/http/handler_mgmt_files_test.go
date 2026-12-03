package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/contract"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newMgmtFilesHarness(t *testing.T) (*mgmtfiles.Service, string) {
	t.Helper()
	base := t.TempDir()
	configDir := filepath.Join(base, "config")
	logDir := filepath.Join(base, "logs")
	require.NoError(t, os.MkdirAll(configDir, 0o755))
	require.NoError(t, os.MkdirAll(logDir, 0o755))
	redirectorPath := filepath.Join(configDir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(redirectorPath, []byte("sites: []\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "notes.txt"), []byte("hello"), 0o644))

	doc := &caddyconfig.Document{
		Paths: &caddyconfig.PathsConfig{Root: base, ConfigDir: "config", Log: "logs"},
	}
	reg, err := mgmtfiles.NewRootRegistry(redirectorPath, doc)
	require.NoError(t, err)
	svc := mgmtfiles.NewService(reg,
		mgmtfiles.WithListenHost("127.0.0.1"),
		mgmtfiles.WithLogger(zap.NewNop()),
		mgmtfiles.WithMutationRateLimit(1000),
	)
	return svc, base
}

func mgmtFilesHandler(t *testing.T, svc *mgmtfiles.Service) http.Handler {
	t.Helper()
	return httpapi.New(teamConfig(t), zap.NewNop()).WithMgmtFiles(svc).Handler()
}

func csrfHeader(req *http.Request) {
	req.Header.Set(mgmtfiles.MgmtActionHeader, mgmtfiles.MgmtActionHeaderValue)
}

func TestMgmtFiles_ListRoots200(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/files/roots", nil)
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var body struct {
		Data []struct {
			ID        string `json:"id"`
			Label     string `json:"label"`
			Available bool   `json:"available"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Data, 1)
}

func TestMgmtFiles_ListAndReadHappyPath(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/files?root=config&path=", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var list struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.NotEmpty(t, list.Data)

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodGet, "/api/v1/mgmt/files/content?root=config&path=config/notes.txt", nil)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var content struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &content))
	assert.Equal(t, "hello", content.Content)
	assert.Equal(t, "utf-8", content.Encoding)
}

func TestMgmtFiles_WriteDeleteHappyPath(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	createPayload, err := json.Marshal(map[string]any{
		"root": "config",
		"path": "scratch.txt",
		"kind": "file",
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/files/entries", bytes.NewReader(createPayload))
	req.Header.Set("Content-Type", "application/json")
	csrfHeader(req)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	writePayload, err := json.Marshal(map[string]any{
		"root":     "config",
		"path":     "scratch.txt",
		"encoding": "utf-8",
		"content":  "draft",
	})
	require.NoError(t, err)

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodPut, "/api/v1/mgmt/files/content", bytes.NewReader(writePayload))
	req.Header.Set("Content-Type", "application/json")
	csrfHeader(req)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	req = mgmtReq(http.MethodDelete, "/api/v1/mgmt/files?root=config&path=scratch.txt", nil)
	csrfHeader(req)
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code)
}

func TestMgmtFiles_TraversalBadRequest(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/files?root=config&path=..%2Fsecret", nil)
	h.ServeHTTP(rec, req)

	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	errObj, _ := body["error"].(map[string]any)
	assert.Equal(t, "bad_request", errObj["code"])
}

func TestMgmtFiles_ProtectedDeleteForbidden(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodDelete, "/api/v1/mgmt/files?root=config&path=config/kcaddy.yaml", nil)
	csrfHeader(req)
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	errObj, _ := body["error"].(map[string]any)
	assert.Equal(t, "forbidden", errObj["code"])
}

func TestMgmtFiles_MutationCSRFRequired(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	payload, _ := json.Marshal(map[string]any{
		"root": "config",
		"path": "new.txt",
		"kind": contract.File,
	})
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/files/entries", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestMgmtFiles_UploadMultipart201(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	require.NoError(t, w.WriteField("root", "config"))
	require.NoError(t, w.WriteField("path", ""))
	part, err := w.CreateFormFile("file", "uploaded.txt")
	require.NoError(t, err)
	_, err = io.Copy(part, strings.NewReader("uploaded"))
	require.NoError(t, err)
	require.NoError(t, w.Close())

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/files/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	csrfHeader(req)
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	var entry struct {
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &entry))
	assert.Equal(t, "uploaded.txt", entry.Name)
}

func TestMgmtFiles_UploadMultipartWithoutCSRF403(t *testing.T) {
	svc, _ := newMgmtFilesHarness(t)
	h := mgmtFilesHandler(t, svc)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	require.NoError(t, w.WriteField("root", "config"))
	require.NoError(t, w.WriteField("path", ""))
	part, err := w.CreateFormFile("file", "nocsrf.txt")
	require.NoError(t, err)
	_, err = io.Copy(part, strings.NewReader("data"))
	require.NoError(t, err)
	require.NoError(t, w.Close())

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, "/api/v1/mgmt/files/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestMgmtConfigPutKcaddyMultipart415(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("content", "sites: []\n"))
	require.NoError(t, mw.Close())

	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPut, "/api/v1/mgmt/config/kcaddy", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
}
