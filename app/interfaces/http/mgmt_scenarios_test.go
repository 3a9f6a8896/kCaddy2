package httpapi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func liveScenarioID() uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("kcaddy://mgmt/scenarios/live"))
}

func componentID(section, identity string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("kcaddy://mgmt/scenarios/live/"+section+"/"+identity))
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func scenariosHandler(t *testing.T, cfgPath string) http.Handler {
	t.Helper()
	t.Setenv("KCADDY_REDIRECTOR_CONFIG", cfgPath)
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)
	return httpapi.NewWithMgmt(teamConfig(t), zap.NewNop(), svc).Handler()
}

func getJSON(t *testing.T, h http.Handler, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, mgmtReq(http.MethodGet, path, nil))
	var body map[string]any
	if rec.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	}
	return rec.Code, body
}

func TestMgmtScenarios_ListLiveRow(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	h := scenariosHandler(t, cfgPath)

	code, body := getJSON(t, h, "/api/v1/mgmt/scenarios")
	assert.NotEqual(t, http.StatusUnauthorized, code)
	assert.NotEqual(t, http.StatusNotImplemented, code)
	require.Equal(t, http.StatusOK, code, body)
	data, ok := body["data"].([]any)
	require.True(t, ok)
	require.Len(t, data, 1)
	assert.Nil(t, body["next_cursor"])
	row, ok := data[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "kcaddy.yaml", row["name"])
	assert.Equal(t, false, row["builtin"])
	assert.Equal(t, true, row["live"])
	assert.Equal(t, liveScenarioID().String(), row["id"])
}

func TestMgmtScenarios_MissingFileEmptyProjection(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "kcaddy.yaml")
	h := scenariosHandler(t, cfgPath)
	id := liveScenarioID().String()

	code, body := getJSON(t, h, "/api/v1/mgmt/scenarios")
	require.Equal(t, http.StatusOK, code, body)
	row := body["data"].([]any)[0].(map[string]any)
	assert.Equal(t, false, row["exists"])
	assert.Equal(t, true, row["decode_ok"])
	assert.EqualValues(t, 0, row["object_count"])
	assert.Nil(t, row["updated_at"])
	assert.Nil(t, row["version"])

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/"+id)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, false, body["exists"])
	assert.Equal(t, true, body["decode_ok"])
	comps := body["components"].(map[string]any)
	for _, key := range []string{"global_settings", "main_site", "reverse_proxy", "response_headers", "filters", "matchers", "site"} {
		arr, ok := comps[key].([]any)
		require.Truef(t, ok, "missing %s", key)
		assert.Empty(t, arr, key)
	}

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/"+id+"/components/site")
	require.Equal(t, http.StatusOK, code, body)
	assert.Empty(t, body["data"])
	assert.Nil(t, body["next_cursor"])
}

func TestMgmtScenarios_UndecodableFile(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw := []byte(": not yaml")
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)
	id := liveScenarioID().String()

	code, body := getJSON(t, h, "/api/v1/mgmt/scenarios")
	require.Equal(t, http.StatusOK, code, body)
	row := body["data"].([]any)[0].(map[string]any)
	assert.Equal(t, true, row["exists"])
	assert.Equal(t, false, row["decode_ok"])
	assert.Equal(t, sha256Hex(raw), row["version"])

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/"+id)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, true, body["exists"])
	assert.Equal(t, false, body["decode_ok"])
	assert.Equal(t, sha256Hex(raw), body["version"])
	rawJSON, err := json.Marshal(body)
	require.NoError(t, err)
	assert.NotContains(t, string(rawJSON), "yaml.parse")
	assert.NotContains(t, string(rawJSON), "invalid YAML")
	comps := body["components"].(map[string]any)
	for _, key := range []string{"global_settings", "main_site", "reverse_proxy", "response_headers", "filters", "matchers", "site"} {
		assert.Empty(t, comps[key])
	}
}

func TestMgmtScenarios_FixtureDecode(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw, err := os.ReadFile(filepath.Join("..", "..", "services", "mgmtscenario", "testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)
	id := liveScenarioID().String()

	code, body := getJSON(t, h, "/api/v1/mgmt/scenarios")
	require.Equal(t, http.StatusOK, code, body)
	row := body["data"].([]any)[0].(map[string]any)
	assert.Equal(t, sha256Hex(raw), row["version"])
	idFromList := row["id"]
	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios")
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, idFromList, body["data"].([]any)[0].(map[string]any)["id"], "same bytes → same live id across two List calls")

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/"+id)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, true, body["exists"])
	assert.Equal(t, true, body["decode_ok"])
	assert.Equal(t, sha256Hex(raw), body["version"])
	comps := body["components"].(map[string]any)
	objectCount := 0
	for _, key := range []string{"global_settings", "main_site", "reverse_proxy", "response_headers", "filters", "matchers", "site"} {
		require.Contains(t, comps, key)
		arr, ok := comps[key].([]any)
		require.Truef(t, ok, "%s must be an array", key)
		objectCount += len(arr)
	}
	assert.EqualValues(t, objectCount, body["object_count"])
	gs := comps["global_settings"].([]any)
	require.Len(t, gs, 1)
	payload := gs[0].(map[string]any)["payload"].(map[string]any)
	require.Contains(t, payload, "paths")
	require.Contains(t, payload, "coraza")
	require.Contains(t, payload, "fingerprints")
	require.Contains(t, payload, "force_rebuild")
	coraza := payload["coraza"].(map[string]any)
	assert.Contains(t, coraza, "crs_enabled")
	assert.NotContains(t, coraza, "enabled")
	assert.Len(t, comps["main_site"].([]any), 1)

	headers := comps["response_headers"].([]any)
	require.Len(t, headers, 2, "helpers.headers maps to response_headers")
	assert.Equal(t, "alpha", headers[0].(map[string]any)["name"])
	assert.Equal(t, "zebra", headers[1].(map[string]any)["name"])

	sites := comps["site"].([]any)
	require.Len(t, sites, 2)
	parked := sites[1].(map[string]any)
	assert.Equal(t, "parked", parked["name"])
	assert.Equal(t, false, parked["enabled"])
	sitePayload := parked["payload"].(map[string]any)
	_, hasEnable := sitePayload["enable"]
	assert.False(t, hasEnable, "sites[].enable must project as enabled")
	assert.Equal(t, false, sitePayload["enabled"])

	gsID := componentID("global_settings", "default").String()
	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/"+id+"/components/global_settings/"+gsID)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, "default", body["name"])

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/"+id+"/components/global_settings/11111111-1111-1111-1111-111111111111")
	require.Equal(t, http.StatusNotFound, code, body)
	errObj, _ := body["error"].(map[string]any)
	assert.Equal(t, "not_found", errObj["code"])

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/11111111-1111-1111-1111-111111111111")
	require.Equal(t, http.StatusNotFound, code, body)
	errObj, _ = body["error"].(map[string]any)
	assert.Equal(t, "not_found", errObj["code"])

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/11111111-1111-1111-1111-111111111111/components/site")
	require.Equal(t, http.StatusNotFound, code, body)

	code, body = getJSON(t, h, "/api/v1/mgmt/scenarios/"+id+"/components/not_a_section")
	assert.Equal(t, http.StatusBadRequest, code, body)
}

func TestMgmtScenarios_CSRFRejectsNonLoopbackIPHost(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodGet, "/api/v1/mgmt/scenarios", nil)
	req.Host = "8.8.8.8:7770"
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestMgmtScenarios_WizardDraftStill200(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, mgmtReq(http.MethodGet, "/api/v1/mgmt/wizard/draft", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotEqual(t, http.StatusNotImplemented, rec.Code)
	var draft map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &draft), rec.Body.String())
	require.Contains(t, draft, "sections")
	require.Contains(t, draft, "schema_version")
	_, hasComponents := draft["components"]
	assert.False(t, hasComponents, "wizard draft must not be a scenario projection")
	_, hasLive := draft["live"]
	assert.False(t, hasLive, "wizard draft must not be a scenario projection")
}

func TestMgmtScenarios_NewWithoutInjectedMgmtStillLive(t *testing.T) {
	cfg, err := config.Parse(config.DefaultYAML())
	require.NoError(t, err)
	cfg.AuthMode = config.AuthModeTeam
	h := httpapi.New(cfg, zap.NewNop()).Handler()
	code, body := getJSON(t, h, "/api/v1/mgmt/scenarios")
	assert.NotEqual(t, http.StatusNotImplemented, code)
	assert.Equal(t, http.StatusOK, code, body)
	data, _ := body["data"].([]any)
	require.Len(t, data, 1)
}

func postJSON(t *testing.T, h http.Handler, path string, payload any) (int, map[string]any, string) {
	t.Helper()
	var rdr *bytes.Reader
	switch v := payload.(type) {
	case string:
		rdr = bytes.NewReader([]byte(v))
	default:
		b, err := json.Marshal(v)
		require.NoError(t, err)
		rdr = bytes.NewReader(b)
	}
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	raw := rec.Body.String()
	var body map[string]any
	if rec.Body.Len() > 0 && json.Valid(rec.Body.Bytes()) {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), raw)
	}
	return rec.Code, body, raw
}

func c7Path(id, section string) string {
	return "/api/v1/mgmt/scenarios/" + id + "/components/" + section + "/validate"
}

func TestMgmtC7_Clean200(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw, err := os.ReadFile(filepath.Join("..", "..", "services", "mgmtscenario", "testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)

	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "response_headers"), map[string]any{
		"payload": map[string]any{},
	})
	assert.NotEqual(t, http.StatusUnauthorized, code)
	assert.NotEqual(t, http.StatusNotImplemented, code)
	require.Equal(t, http.StatusOK, code, rawBody)
	assert.Equal(t, true, body["ok"])
	issues, ok := body["issues"].([]any)
	require.True(t, ok)
	assert.Empty(t, issues)
}

func TestMgmtC7_ValidationFailed422(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw, err := os.ReadFile(filepath.Join("..", "..", "services", "mgmtscenario", "testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)

	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "response_headers"), map[string]any{
		"payload": map[string]any{
			"alpha": map[string]any{"set": []any{"not-a-kv"}},
		},
	})
	require.Equal(t, http.StatusUnprocessableEntity, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "validation_failed", errObj["code"])
	issues, ok := body["issues"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, issues)
	lower := strings.ToLower(rawBody)
	assert.NotContains(t, lower, `"received"`)
	assert.NotContains(t, lower, `"example"`)
}

func TestMgmtC7_MalformedJSON400(t *testing.T) {
	h := scenariosHandler(t, filepath.Join(t.TempDir(), "kcaddy.yaml"))
	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "filters"), `{`)
	require.Equal(t, http.StatusBadRequest, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "bad_request", errObj["code"])
	_, hasIssues := body["issues"]
	assert.False(t, hasIssues, "400 must be Error only")
}

func TestMgmtC7_UnknownTopLevelField400(t *testing.T) {
	h := scenariosHandler(t, filepath.Join(t.TempDir(), "kcaddy.yaml"))
	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "filters"), map[string]any{
		"payload": map[string]any{},
		"extra":   true,
	})
	require.Equal(t, http.StatusBadRequest, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "bad_request", errObj["code"])
	_, hasIssues := body["issues"]
	assert.False(t, hasIssues, "400 must be Error only")
}

func TestMgmtC7_UnknownScenario404(t *testing.T) {
	h := scenariosHandler(t, filepath.Join(t.TempDir(), "kcaddy.yaml"))
	code, body, rawBody := postJSON(t, h, c7Path("11111111-1111-1111-1111-111111111111", "site"), map[string]any{
		"payload": map[string]any{},
	})
	require.Equal(t, http.StatusNotFound, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "not_found", errObj["code"])
}

func TestMgmtC7_InvalidSection400(t *testing.T) {
	h := scenariosHandler(t, filepath.Join(t.TempDir(), "kcaddy.yaml"))
	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "not_a_section"), map[string]any{
		"payload": map[string]any{},
	})
	require.Equal(t, http.StatusBadRequest, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "bad_request", errObj["code"])
}

func TestMgmtC7_MissingYAMLNot404(t *testing.T) {
	h := scenariosHandler(t, filepath.Join(t.TempDir(), "kcaddy.yaml"))
	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "response_headers"), map[string]any{
		"payload": map[string]any{
			"alpha": map[string]any{"set": []any{"Server: nginx"}},
		},
	})
	assert.NotEqual(t, http.StatusNotFound, code, rawBody)
	assert.Contains(t, []int{http.StatusOK, http.StatusUnprocessableEntity}, code)
	if code == http.StatusOK {
		assert.Equal(t, true, body["ok"])
	}
}

func TestMgmtC7_Y2ConfigValidateStill200Valid(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw, err := os.ReadFile(filepath.Join("..", "..", "services", "mgmtscenario", "testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)

	code, body, rawBody := postJSON(t, h, "/api/v1/mgmt/config/validate", map[string]any{})
	require.Equal(t, http.StatusOK, code, rawBody)
	assert.NotEqual(t, http.StatusUnprocessableEntity, code)
	assert.NotEqual(t, http.StatusNotImplemented, code)
	_, hasValid := body["valid"]
	assert.True(t, hasValid, "Y2 must still include valid")
	assert.IsType(t, false, body["valid"])
}

func TestMgmtScenarios_FiveNewOpsAndY2Not501(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw, err := os.ReadFile(filepath.Join("..", "..", "services", "mgmtscenario", "testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)
	id := liveScenarioID().String()
	gsID := componentID("global_settings", "default").String()

	type step struct {
		name   string
		method string
		path   string
		body   any
	}
	steps := []step{
		{name: "S1 list", method: http.MethodGet, path: "/api/v1/mgmt/scenarios"},
		{name: "S2 get", method: http.MethodGet, path: "/api/v1/mgmt/scenarios/" + id},
		{name: "C1 list section", method: http.MethodGet, path: "/api/v1/mgmt/scenarios/" + id + "/components/site"},
		{name: "C2 get component", method: http.MethodGet, path: "/api/v1/mgmt/scenarios/" + id + "/components/global_settings/" + gsID},
		{name: "C7 validate", method: http.MethodPost, path: c7Path(id, "response_headers"), body: map[string]any{"payload": map[string]any{}}},
		{name: "Y2 config validate", method: http.MethodPost, path: "/api/v1/mgmt/config/validate", body: map[string]any{}},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			var code int
			var body map[string]any
			if s.method == http.MethodPost {
				var raw string
				code, body, raw = postJSON(t, h, s.path, s.body)
				assert.NotEqual(t, http.StatusNotImplemented, code, raw)
			} else {
				code, body = getJSON(t, h, s.path)
				assert.NotEqual(t, http.StatusNotImplemented, code, body)
			}
			require.Equal(t, http.StatusOK, code, body)
		})
	}
}

func TestMgmtC7_OutOfScope422(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw, err := os.ReadFile(filepath.Join("..", "..", "services", "mgmtscenario", "testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)

	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "filters"), map[string]any{
		"payload": map[string]any{
			"sites":     map[string]any{"evil": map[string]any{"sitename": "evil"}},
			"Caddyfile": map[string]any{"import_folders": []any{"pwned"}},
			"block_bots": map[string]any{
				"type": "blacklist",
				"kind": "ua",
				"list": []any{"curl"},
			},
		},
	})
	require.Equal(t, http.StatusUnprocessableEntity, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "validation_failed", errObj["code"])
	issues, ok := body["issues"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, issues)
	found := false
	for _, rawIss := range issues {
		iss, _ := rawIss.(map[string]any)
		if iss["code"] == "scope.out_of_scope" {
			found = true
		}
		_, hasReceived := iss["received"]
		assert.False(t, hasReceived)
		_, hasExample := iss["example"]
		assert.False(t, hasExample)
	}
	assert.True(t, found, "C7 must surface scope.out_of_scope; body=%s", rawBody)
	lower := strings.ToLower(rawBody)
	assert.NotContains(t, lower, `"received"`)
	assert.NotContains(t, lower, `"example"`)
}

func TestMgmtC7_CleanHeadersIgnoresDirtyLiveSites(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`
helpers:
  headers:
    h1:
      set:
        - "X-One: a"
    h2:
      set:
        - "X-Two: b"
sites:
  - sitename: broken
    domains: ""
`), 0o600))
	h := scenariosHandler(t, cfgPath)

	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "response_headers"), map[string]any{
		"payload": map[string]any{
			"h1": map[string]any{"set": []any{"X-One: a"}},
		},
	})
	require.Equal(t, http.StatusOK, code, rawBody)
	assert.Equal(t, true, body["ok"])
	for _, rawIss := range issuesSlice(body) {
		iss, _ := rawIss.(map[string]any)
		assert.NotEqual(t, "sites.domains", iss["code"])
	}
}

func TestMgmtC7_MissingPayload400(t *testing.T) {
	h := scenariosHandler(t, filepath.Join(t.TempDir(), "kcaddy.yaml"))
	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "filters"), map[string]any{})
	require.Equal(t, http.StatusBadRequest, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "bad_request", errObj["code"])
	_, hasIssues := body["issues"]
	assert.False(t, hasIssues, "400 must be Error only")
}

func TestMgmtC7_DoesNotWriteDisk(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	raw, err := os.ReadFile(filepath.Join("..", "..", "services", "mgmtscenario", "testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, raw, 0o600))
	h := scenariosHandler(t, cfgPath)

	before, err := os.ReadFile(cfgPath)
	require.NoError(t, err)

	code, _, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "response_headers"), map[string]any{
		"payload": map[string]any{},
	})
	require.Equal(t, http.StatusOK, code, rawBody)

	code, _, rawBody = postJSON(t, h, c7Path(liveScenarioID().String(), "response_headers"), map[string]any{
		"payload": map[string]any{
			"alpha": map[string]any{"set": []any{"not-a-kv"}},
		},
	})
	require.Equal(t, http.StatusUnprocessableEntity, code, rawBody)

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "C7 must be validate-without-save (no disk write)")
}

func TestMgmtC7_CSRFRejectsNonLoopbackIPHost(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	req := mgmtReq(http.MethodPost, c7Path(liveScenarioID().String(), "filters"), bytes.NewReader([]byte(`{"payload":{}}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Host = "8.8.8.8:7770"
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func issuesSlice(body map[string]any) []any {
	issues, _ := body["issues"].([]any)
	return issues
}

func TestMgmtC7_UndecodableDisk422YamlParse(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(": not yaml"), 0o600))
	h := scenariosHandler(t, cfgPath)

	code, body, rawBody := postJSON(t, h, c7Path(liveScenarioID().String(), "response_headers"), map[string]any{
		"payload": map[string]any{
			"alpha": map[string]any{"set": []any{"Server: nginx"}},
		},
	})
	require.Equal(t, http.StatusUnprocessableEntity, code, rawBody)
	errObj, _ := body["error"].(map[string]any)
	require.NotNil(t, errObj)
	assert.Equal(t, "validation_failed", errObj["code"])
	issues, ok := body["issues"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, issues)
	found := false
	for _, raw := range issues {
		iss, _ := raw.(map[string]any)
		c, _ := iss["code"].(string)
		if c == "yaml.parse" || c == "yaml.root_kind" {
			found = true
			break
		}
	}
	assert.True(t, found, "C7 on undecodable disk must surface yaml.parse (or yaml.root_kind); body=%s", rawBody)
}
