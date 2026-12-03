package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// catalogGet issues GET /api/v1/mgmt/config/catalog against a memory-mode server.
func catalogGet(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, mgmtReq(http.MethodGet, "/api/v1/mgmt/config/catalog", nil))
	return rec
}

func TestConfigCatalog_SectionsShape(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := catalogGet(t, h)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var env struct {
		Version  string          `json:"version"`
		Sections json.RawMessage `json:"sections"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	assert.NotEmpty(t, env.Version)

	var sections []api.MgmtConfigSection
	require.NoError(t, json.Unmarshal(env.Sections, &sections))

	ids := make([]string, 0, len(sections))
	byID := map[string]api.MgmtConfigSection{}
	for _, s := range sections {
		ids = append(ids, string(s.Id))
		byID[string(s.Id)] = s
	}
	assert.Equal(t, caddyconfig.SectionIDs(), ids)
	assert.Len(t, ids, 11)

	sites, ok := byID["sites"]
	require.True(t, ok, "sites section present")
	assert.Equal(t, api.MgmtConfigSectionKind("list"), sites.Kind)
	require.NotNil(t, sites.KeyField)
	assert.Equal(t, "sitename", *sites.KeyField)

	doc, ok := byID["document"]
	require.True(t, ok, "document section present")
	assert.False(t, doc.Templatable, "document is not templatable")

	// A nested object-list field (handle) carries its own fields through the
	// free-form fields map.
	var handle *api.MgmtConfigField
	for i := range sites.Fields {
		if sites.Fields[i].Key == "handle" {
			handle = &sites.Fields[i]
		}
	}
	require.NotNil(t, handle, "sites has a handle field")
	require.NotNil(t, handle.Fields, "handle field carries nested fields")
	assert.NotEmpty(t, *handle.Fields)
}

func TestConfigCatalog_VersionStableNoETag(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()

	rec1 := catalogGet(t, h)
	rec2 := catalogGet(t, h)
	require.Equal(t, http.StatusOK, rec1.Code)
	require.Equal(t, http.StatusOK, rec2.Code)

	var v1, v2 struct {
		Version string `json:"version"`
	}
	require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &v1))
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &v2))
	assert.Equal(t, v1.Version, v2.Version, "version is stable across calls")
	assert.NotEmpty(t, v1.Version)

	assert.Empty(t, rec1.Header().Get("ETag"), "no ETag header")
}

// TestConfigCatalog_RoundTripNoFieldLost proves the serialised sections parse into
// the generated api.MgmtConfigSection type and re-marshal without dropping a key.
func TestConfigCatalog_RoundTripNoFieldLost(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := catalogGet(t, h)
	require.Equal(t, http.StatusOK, rec.Code)

	var env struct {
		Sections json.RawMessage `json:"sections"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))

	var typed []api.MgmtConfigSection
	require.NoError(t, json.Unmarshal(env.Sections, &typed), "sections parse into the generated type")

	roundTrip, err := json.Marshal(typed)
	require.NoError(t, err)

	var original, after []any
	require.NoError(t, json.Unmarshal(env.Sections, &original))
	require.NoError(t, json.Unmarshal(roundTrip, &after))
	require.Len(t, after, len(original))
	for i := range original {
		assertKeysSubset(t, original[i], after[i], "sections["+strconv.Itoa(i)+"]")
	}
}

// assertKeysSubset asserts every key present in want is present in got, recursing
// into nested objects and arrays. It proves no field was lost on the round-trip.
func assertKeysSubset(t *testing.T, want, got any, path string) {
	t.Helper()
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		require.True(t, ok, "%s: want object, got %T", path, got)
		for k, wv := range w {
			gv, present := g[k]
			require.True(t, present, "%s: key %q lost on round-trip", path, k)
			assertKeysSubset(t, wv, gv, path+"."+k)
		}
	case []any:
		g, ok := got.([]any)
		require.True(t, ok, "%s: want array, got %T", path, got)
		require.Len(t, g, len(w), "%s: array length changed", path)
		for i := range w {
			assertKeysSubset(t, w[i], g[i], path+"["+strconv.Itoa(i)+"]")
		}
	}
}

func TestConfigStarters_ListMinimalAndExample(t *testing.T) {
	h := httpapi.New(teamConfig(t), zap.NewNop()).Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, mgmtReq(http.MethodGet, "/api/v1/mgmt/config/starters", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var list api.MgmtConfigStarterList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	assert.Nil(t, list.NextCursor, "next_cursor is null")

	have := map[string]api.MgmtConfigStarter{}
	for _, s := range list.Data {
		have[s.Id] = s
	}
	require.Contains(t, have, "minimal")
	require.Contains(t, have, "example")
	assert.NotEmpty(t, have["minimal"].Content)
	assert.NotEmpty(t, have["example"].Name)
}

// validateScenario POSTs a document to the engagement validate endpoint.
func validateScenario(t *testing.T, h http.Handler, engID, content, action string) *httptest.ResponseRecorder {
	t.Helper()
	body := mustJSON(t, map[string]string{"content": content})
	return scenReq(t, h, http.MethodPost, "/engagements/"+engID+"/scenarios/validate", body, action)
}

func TestValidateScenario_ValidDocument(t *testing.T) {
	h, _, _, content := scenEnv(t)

	rec := validateScenario(t, h, "default", content, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var res api.MgmtStoreValidateResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
	assert.True(t, res.Valid, "a clean document is valid")
	require.NotNil(t, res.Summary)
	require.NotNil(t, res.Summary.Objects)
	assert.Greater(t, *res.Summary.Objects, int32(0), "summary.objects > 0")
	require.NotNil(t, res.Summary.Sections)
	assert.Contains(t, *res.Summary.Sections, "paths")
}

func TestValidateScenario_UnknownRootKey(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	rec := validateScenario(t, h, "default", "bogus_root_key: 1\n", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var res api.MgmtStoreValidateResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
	assert.False(t, res.Valid)
	found := false
	for _, iss := range res.Issues {
		if iss.Code == "root.unknown_key" {
			found = true
			require.NotNil(t, iss.Line, "root.unknown_key carries a line number")
			assert.Greater(t, *iss.Line, int32(0))
		}
	}
	assert.True(t, found, "an unknown root key is reported")
}

func TestValidateScenario_DuplicateKeyIsError(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	dup := "Caddyfile:\n  import_folders:\n    - sites-enabled\n  encode: gzip\n  encode: zstd\n"
	rec := validateScenario(t, h, "default", dup, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var res api.MgmtStoreValidateResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
	assert.False(t, res.Valid)
	errored := false
	for _, iss := range res.Issues {
		if iss.Code == "yaml.duplicate_key" {
			errored = true
			assert.Equal(t, api.MgmtLintIssueSeverityError, iss.Severity)
		}
	}
	assert.True(t, errored, "duplicate key is an error under the create-path rules")
}

func TestValidateScenario_NoActionHeaderSucceeds(t *testing.T) {
	h, _, _, content := scenEnv(t)

	rec := validateScenario(t, h, "default", content, "") // no X-KCaddy-Mgmt-Action
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestValidateScenario_MalformedJSONIs400(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/validate", "{not json", "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "bad_request", errCode(t, rec))
}

func TestValidateScenario_MissingContentIs400(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/validate", `{}`, "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "bad_request", errCode(t, rec))
}

func TestValidateScenario_UnknownEngagementIs404(t *testing.T) {
	h, _, _, content := scenEnv(t)

	rec := validateScenario(t, h, "ffffffff", content, "")
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, "not_found", errCode(t, rec))
}

func TestConfigEndpoints_WriteNothing(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)

	h.ServeHTTP(httptest.NewRecorder(), mgmtReq(http.MethodGet, "/api/v1/mgmt/config/catalog", nil))
	h.ServeHTTP(httptest.NewRecorder(), mgmtReq(http.MethodGet, "/api/v1/mgmt/config/starters", nil))
	rec := validateScenario(t, h, "default", content, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	_, statErr := os.Stat(storeDirFor(root, cfgPath))
	assert.True(t, os.IsNotExist(statErr), "the read-only endpoints must not create the store dir")
}
