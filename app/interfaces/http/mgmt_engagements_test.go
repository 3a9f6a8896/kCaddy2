package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func engagementServer(t *testing.T) http.Handler {
	t.Helper()
	root := t.TempDir()
	t.Setenv("KCADDY_ROOT", root)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("paths:\n  root: "+root+"\n"), 0o600))
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)
	return httpapi.NewWithMgmt(teamConfig(t), zap.NewNop(), svc).Handler()
}

func engagementDo(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := mgmtReq(method, "/api/v1/mgmt"+path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestMgmtEngagements_CreateRenameAndScopedConfig(t *testing.T) {
	h := engagementServer(t)

	code, list := engagementDo(t, h, http.MethodGet, "/engagements", "")
	require.Equal(t, http.StatusOK, code)
	require.Len(t, list["data"], 1)

	code, created := engagementDo(t, h, http.MethodPost, "/engagements", `{"name":"Red team"}`)
	require.Equal(t, http.StatusCreated, code)
	id := created["id"].(string)
	require.Nil(t, created["process"])

	code, renamed := engagementDo(t, h, http.MethodPatch, "/engagements/"+id, `{"name":"Blue"}`)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "Blue", renamed["name"])

	code, _ = engagementDo(t, h, http.MethodPost, "/engagements", `{"name":""}`)
	require.Equal(t, http.StatusBadRequest, code)

	// Each engagement edits its own kcaddy.yaml, not the default's.
	code, cfg := engagementDo(t, h, http.MethodGet, "/engagements/"+id+"/config/kcaddy", "")
	require.Equal(t, http.StatusOK, code)
	require.Contains(t, cfg["path"], id)

	code, _ = engagementDo(t, h, http.MethodGet, "/engagements/nope/config/kcaddy", "")
	require.Equal(t, http.StatusNotFound, code)
}

func TestMgmtEngagements_ControlWithoutProcessIs502AndKillConflicts(t *testing.T) {
	h := engagementServer(t)
	_, created := engagementDo(t, h, http.MethodPost, "/engagements", `{"name":"x"}`)
	id := created["id"].(string)

	code, _ := engagementDo(t, h, http.MethodPost, "/engagements/"+id+"/control/reload", "")
	require.Equal(t, http.StatusBadGateway, code)

	code, _ = engagementDo(t, h, http.MethodDelete, "/engagements/"+id+"/process", "")
	require.Equal(t, http.StatusConflict, code)

	code, _ = engagementDo(t, h, http.MethodPost, "/engagements/"+id+"/process", `{"mode":"bogus"}`)
	require.Equal(t, http.StatusBadRequest, code)
}
