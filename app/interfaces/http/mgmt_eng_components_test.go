package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// createCompScenario creates one scenario (inactive) and returns its sha token.
func createCompScenario(t *testing.T, h http.Handler, name, content string) string {
	t.Helper()
	body := mustJSON(t, map[string]string{"name": name, "content": content})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", body, "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var d api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &d))
	return d.Sha256
}

func compPath(scenario, section, id string) string {
	return "/engagements/default/scenarios/" + scenario + "/components/" + section + "/" + id
}

func compID(section, name string) string {
	return scenariostore.ComponentID(section, name).String()
}

func decodeResult(t *testing.T, rec interface{ Bytes() []byte }) api.MgmtStoreComponentResult {
	t.Helper()
	var res api.MgmtStoreComponentResult
	require.NoError(t, json.Unmarshal(rec.Bytes(), &res))
	return res
}

func TestComponentsHTTP_ListVirtualNoStoreDirAndBadSection(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	// Rewrite kcaddy.yaml with a header profile so the virtual scenario has one.
	require.NoError(t, os.WriteFile(cfgPath, []byte(headersDoc(root, "profa")), 0o600))

	rec := scenReq(t, h, http.MethodGet, "/engagements/default/scenarios/default/components", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list api.MgmtStoreComponentList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	names := map[string]bool{}
	for _, c := range list.Data {
		names[string(c.Section)+"/"+c.Name] = true
	}
	assert.True(t, names["paths/default"])
	assert.True(t, names["headers/profa"])

	_, statErr := os.Stat(storeDirFor(root, cfgPath))
	assert.True(t, os.IsNotExist(statErr), "a component list must not create the store dir")

	// Unknown section query is 400 invalid_section.
	rec = scenReq(t, h, http.MethodGet, "/engagements/default/scenarios/default/components?section=nope", "", "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "invalid_section", errCode(t, rec))
}

func TestComponentsHTTP_UnknownSectionAndComponent(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	createCompScenario(t, h, "s", headersDoc(root, "profa"))

	// Unknown {section} in a GET path is 400 invalid_section (checked before the id).
	rec := scenReq(t, h, http.MethodGet, compPath("s", "nope", compID("headers", "profa")), "", "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "invalid_section", errCode(t, rec))

	// A valid but unknown componentId is 404.
	rec = scenReq(t, h, http.MethodGet, compPath("s", "headers", compID("headers", "ghost")), "", "")
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Equal(t, "not_found", errCode(t, rec))
}

func TestComponentsHTTP_UpdateKeepsSiblingCommentAndOrder(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	content := fmt.Sprintf("# cfg\npaths:\n  root: %q\nhelpers:\n  headers:\n    # keep me\n    profa:\n      set:\n        - \"Server: a\"\n    profb:\n      set:\n        - \"Server: b\"\n    profc:\n      set:\n        - \"Server: c\"\n", root)
	sha := createCompScenario(t, h, "s", content)

	body := mustJSON(t, map[string]any{"values": map[string]any{"set": []string{"Server: b2"}}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPut, compPath("s", "headers", compID("headers", "profb")), body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	after, err := os.ReadFile(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "s.yaml"))
	require.NoError(t, err)
	text := string(after)
	assert.Contains(t, text, "keep me", "the sibling comment survives")
	assert.Contains(t, text, "Server: b2", "the edited value is written")
	ia, ib, ic := strings.Index(text, "profa"), strings.Index(text, "profb"), strings.Index(text, "profc")
	assert.True(t, ia < ib && ib < ic, "object order is preserved")
}

func TestComponentsHTTP_UpdateActiveWritesBothInactiveOnlyScenario(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	dir := storeDirFor(root, cfgPath)

	// Create and activate a headers scenario so it is the active copy.
	actContent := headersDoc(root, "h1")
	createCompScenario(t, h, "act", actContent)
	act := mustJSON(t, map[string]any{"if_match_sha256": scenSHA(content)})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/act/activate", act, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := mustJSON(t, map[string]any{"values": map[string]any{"set": []string{"Server: edited"}}, "if_match_sha256": scenSHA(actContent)})
	rec = scenReq(t, h, http.MethodPut, compPath("act", "headers", compID("headers", "h1")), body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "act.yaml"))
	require.NoError(t, err)
	kdata, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, scen, kdata, "an active component edit writes both files")

	// Inactive scenario: kcaddy.yaml is untouched.
	inContent := headersDoc(root, "g1")
	shaIn := createCompScenario(t, h, "inact", inContent)
	before, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	body = mustJSON(t, map[string]any{"values": map[string]any{"set": []string{"Server: zzz"}}, "if_match_sha256": shaIn})
	rec = scenReq(t, h, http.MethodPut, compPath("inact", "headers", compID("headers", "g1")), body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "an inactive component edit leaves kcaddy.yaml unchanged")
}

func TestComponentsHTTP_RenameReverseProxyCascadesToTwoSites(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	content := fmt.Sprintf("# rp\npaths:\n  root: %q\nhelpers:\n  reverse_proxy:\n    rp1:\n      uri: http://up:8080\nsites:\n  - sitename: s1\n    domains: a.example\n    reverse_proxy_template: rp1\n  - sitename: s2\n    domains: b.example\n    reverse_proxy_template: rp1\n", root)
	sha := createCompScenario(t, h, "s", content)

	body := mustJSON(t, map[string]any{"name": "rp2", "values": map[string]any{"uri": "http://up:8080"}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPut, compPath("s", "reverse_proxy", compID("reverse_proxy", "rp1")), body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	res := decodeResult(t, rec.Body)
	require.NotNil(t, res.RenamedRefs)
	assert.Equal(t, int32(2), *res.RenamedRefs, "both sites are rewritten")
	assert.Equal(t, scenariostore.ComponentID("reverse_proxy", "rp2"), res.Component.Id, "the id is of the new name")
}

func TestComponentsHTTP_RenameMatcherReportsUnrewrittenGlobAndRawText(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	content := fmt.Sprintf("# m\npaths:\n  root: %q\nhelpers:\n  matchers:\n    m1:\n      - path: /a\nCaddyfile:\n  import_folders:\n    - sites-enabled\n  matchers_templates: \"m*\"\n  custom_config: \"@m1 something\"\n", root)
	sha := createCompScenario(t, h, "s", content)

	body := mustJSON(t, map[string]any{"name": "renamed1", "values": []map[string]any{{"path": "/a"}}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPut, compPath("s", "matchers", compID("matchers", "m1")), body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	res := decodeResult(t, rec.Body)
	require.NotNil(t, res.UnrewrittenRefs)
	kinds := map[api.MgmtStoreReferenceKind]bool{}
	for _, r := range *res.UnrewrittenRefs {
		kinds[r.Kind] = true
	}
	assert.True(t, kinds[api.MgmtStoreReferenceKindGlob], "the glob is unrewritten")
	assert.True(t, kinds[api.MgmtStoreReferenceKindRawText], "the @name in custom_config is unrewritten")

	after, err := os.ReadFile(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "s.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(after), "m*", "the glob text is unchanged")
	assert.Contains(t, string(after), "@m1", "the raw @name text is unchanged")
}

func TestComponentsHTTP_DeleteReferencedIsBlocked(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	content := fmt.Sprintf("# h\npaths:\n  root: %q\nhelpers:\n  headers:\n    h1:\n      set:\n        - \"Server: nginx\"\nsites:\n  - sitename: s1\n    domains: a.example\n    headers_template: h1\n", root)
	sha := createCompScenario(t, h, "s", content)

	rec := scenReq(t, h, http.MethodDelete, compPath("s", "headers", compID("headers", "h1"))+"?if_match_sha256="+sha, "", "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	var e api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	assert.Equal(t, "component_referenced", e.Error.Code)
	require.NotNil(t, e.References)
	require.Len(t, *e.References, 1)
	ref := (*e.References)[0]
	assert.Equal(t, api.MgmtConfigSectionId("sites"), ref.Section)
	assert.Equal(t, "s1", ref.Name, "the reference names the site")
	assert.Contains(t, ref.Field, "headers_template")

	// Nothing was written: the component is still there.
	rec = scenReq(t, h, http.MethodGet, compPath("s", "headers", compID("headers", "h1")), "", "")
	require.Equal(t, http.StatusOK, rec.Code)
	after, err := os.ReadFile(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "s.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(after), "h1")
}

func TestComponentsHTTP_DeleteUnreferencedTrashesFragment(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	content := fmt.Sprintf("# h\npaths:\n  root: %q\nhelpers:\n  headers:\n    # the note\n    h1:\n      set:\n        - \"Server: nginx\"\n", root)
	sha := createCompScenario(t, h, "s", content)

	rec := scenReq(t, h, http.MethodDelete, compPath("s", "headers", compID("headers", "h1"))+"?if_match_sha256="+sha, "", "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var tr api.MgmtStoreTrashed
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &tr))
	require.Contains(t, tr.Trashed, "-component-")
	require.NotNil(t, tr.ScenarioSha256)

	dir := storeDirFor(root, cfgPath)
	moved, err := os.ReadFile(filepath.Join(dir, tr.Trashed))
	require.NoError(t, err)
	assert.Contains(t, string(moved), "the note", "trash holds the note")
	assert.Contains(t, string(moved), "Server: nginx", "trash holds the value")

	after, err := os.ReadFile(filepath.Join(dir, "scenarios", "s.yaml"))
	require.NoError(t, err)
	assert.NotContains(t, string(after), "h1", "the object is gone from the scenario")
}

func TestComponentsHTTP_CreateExistsCopyOfAndSingleton(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	sha := createCompScenario(t, h, "s", headersDoc(root, "h1"))

	// Existing name is 409 component_exists.
	body := mustJSON(t, map[string]any{"name": "h1", "values": map[string]any{"set": []string{"X: y"}}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/s/components/headers", body, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "component_exists", errCode(t, rec))

	// copy_of duplicates the source values under the new name.
	body = mustJSON(t, map[string]any{"name": "h2", "copy_of": compID("headers", "h1"), "if_match_sha256": sha})
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/s/components/headers", body, "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	res := decodeResult(t, rec.Body)
	vals, _ := res.Component.Values.(map[string]any)
	set, _ := vals["set"].([]any)
	require.Len(t, set, 1)
	assert.Equal(t, "Server: nginx", set[0])

	// A second caddyfile singleton is 409 component_exists.
	cf := fmt.Sprintf("# cf\npaths:\n  root: %q\nCaddyfile:\n  import_folders:\n    - sites-enabled\n", root)
	shaCF := createCompScenario(t, h, "c", cf)
	body = mustJSON(t, map[string]any{"name": "default", "values": map[string]any{"import_folders": []string{"other"}}, "if_match_sha256": shaCF})
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/c/components/caddyfile", body, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "component_exists", errCode(t, rec))
}

func TestComponentsHTTP_SanitiseNewlineTooLongAndNote(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	base := fmt.Sprintf("# base\npaths:\n  root: %q\n", root)

	// A newline in a single-line field is removed.
	sha := createCompScenario(t, h, "s", base)
	body := mustJSON(t, map[string]any{"name": "hn", "note": "the note", "values": map[string]any{"set": []string{"A: b\nc"}}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/s/components/headers", body, "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	res := decodeResult(t, rec.Body)
	vals, _ := res.Component.Values.(map[string]any)
	set, _ := vals["set"].([]any)
	require.Len(t, set, 1)
	assert.NotContains(t, set[0].(string), "\n", "the newline is stripped")
	require.NotNil(t, res.Component.Note)
	assert.Equal(t, "the note", *res.Component.Note, "the note is stored as the head comment")

	// A 3000-character uri is 422 value.too_long.
	sha2 := createCompScenario(t, h, "r", base)
	body = mustJSON(t, map[string]any{"name": "rp", "values": map[string]any{"uri": strings.Repeat("a", 3000)}, "if_match_sha256": sha2})
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/r/components/reverse_proxy", body, "1")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	var e api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	require.NotNil(t, e.Issues)
	found := false
	for _, iss := range *e.Issues {
		if iss.Code == "value.too_long" {
			found = true
		}
	}
	assert.True(t, found, "value.too_long is reported")
}

func TestComponentsHTTP_StyleChangedWarning(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	content := fmt.Sprintf("# s\npaths:\n  root: %q\nhelpers:\n  reverse_proxy:\n    a:\n      matcher: '*'\n      uri: http://a:8080\n      custom_config: |\n        line one \n        line two\n    b:\n      matcher: '*'\n      uri: http://b:8080\n", root)
	sha := createCompScenario(t, h, "s", content)

	body := mustJSON(t, map[string]any{"values": map[string]any{"matcher": "*", "uri": "http://b2:8080"}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPut, compPath("s", "reverse_proxy", compID("reverse_proxy", "b")), body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	res := decodeResult(t, rec.Body)
	found := false
	for _, iss := range res.Warnings {
		if iss.Code == "style_changed" {
			found = true
		}
	}
	assert.True(t, found, "a style_changed warning is returned")
}

func TestComponentsHTTP_FieldErrorInsideObjectIs422(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	content := fmt.Sprintf("# rp\npaths:\n  root: %q\nhelpers:\n  reverse_proxy:\n    rp:\n      uri: http://up:8080\n", root)
	sha := createCompScenario(t, h, "s", content)

	// Empty values remove the required uri; the error is inside the object.
	body := mustJSON(t, map[string]any{"values": map[string]any{}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPut, compPath("s", "reverse_proxy", compID("reverse_proxy", "rp")), body, "1")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	var e api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	require.NotNil(t, e.Issues)
	under := false
	for _, iss := range *e.Issues {
		if iss.Path != nil && strings.HasPrefix(*iss.Path, "helpers.reverse_proxy.rp") {
			under = true
			assert.True(t, iss.OutsideObject == nil || !*iss.OutsideObject, "an inside-object issue is not flagged outside")
		}
	}
	assert.True(t, under, "the error is under the object path")
}

func TestComponentsHTTP_CrossObjectErrorIsOutsideObject(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	content := fmt.Sprintf("# hp\npaths:\n  root: %q\nhoneypot:\n  sites:\n    - s1\nsites:\n  - sitename: s1\n    domains: a.example\n", root)
	sha := createCompScenario(t, h, "s", content)

	// Change the sitename so honeypot.sites now names an unknown site.
	body := mustJSON(t, map[string]any{"values": map[string]any{"sitename": "s2", "domains": "a.example"}, "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPut, compPath("s", "sites", compID("sites", "s1")), body, "1")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	var e api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	require.NotNil(t, e.Issues)
	outside := false
	for _, iss := range *e.Issues {
		if iss.OutsideObject != nil && *iss.OutsideObject {
			outside = true
		}
	}
	assert.True(t, outside, "at least one issue is flagged outside_object")

	// Nothing was written.
	after, err := os.ReadFile(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "s.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(after), "sitename: s1", "the edit wrote nothing")
}

func TestComponentsHTTP_ConcurrencyGuards(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	sha := createCompScenario(t, h, "s", headersDoc(root, "h1"))

	// Stale token is 409 conflict.
	body := mustJSON(t, map[string]any{"values": map[string]any{"set": []string{"X: y"}}, "if_match_sha256": "stale"})
	rec := scenReq(t, h, http.MethodPut, compPath("s", "headers", compID("headers", "h1")), body, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "conflict", errCode(t, rec))

	// Missing X-KCaddy-Mgmt-Action header is 403.
	body = mustJSON(t, map[string]any{"values": map[string]any{"set": []string{"X: y"}}, "if_match_sha256": sha})
	rec = scenReq(t, h, http.MethodPut, compPath("s", "headers", compID("headers", "h1")), body, "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Equal(t, "forbidden", errCode(t, rec))
}

func TestComponentsHTTP_ActiveDriftIs409(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	// Activate a headers scenario, then drift kcaddy.yaml out of band.
	actContent := headersDoc(root, "h1")
	createCompScenario(t, h, "act", actContent)
	act := mustJSON(t, map[string]any{"if_match_sha256": scenSHA(content)})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/act/activate", act, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	require.NoError(t, os.WriteFile(cfgPath, []byte(actContent+"force_rebuild: true\n"), 0o600))

	body := mustJSON(t, map[string]any{"values": map[string]any{"set": []string{"X: y"}}, "if_match_sha256": scenSHA(actContent)})
	rec = scenReq(t, h, http.MethodPut, compPath("act", "headers", compID("headers", "h1")), body, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "active_drift", errCode(t, rec))
}

func TestComponentsHTTP_DuplicateSitenameIsAmbiguous(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	// A duplicate sitename is an error on create, so write the scenario straight
	// to disk after the store exists.
	materialiseDefault(t, h)
	content := fmt.Sprintf("# dup\npaths:\n  root: %q\nsites:\n  - sitename: dup\n    domains: a.example\n  - sitename: dup\n    domains: b.example\n", root)
	require.NoError(t, os.WriteFile(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "s.yaml"), []byte(content), 0o600))
	sha := scenSHA(content)

	// The list shows both rows with the same id.
	rec := scenReq(t, h, http.MethodGet, "/engagements/default/scenarios/s/components?section=sites", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list api.MgmtStoreComponentList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Len(t, list.Data, 2)
	assert.Equal(t, list.Data[0].Id, list.Data[1].Id, "both rows share one id")

	id := compID("sites", "dup")
	rec = scenReq(t, h, http.MethodGet, compPath("s", "sites", id), "", "")
	require.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "conflict", errCode(t, rec))

	body := mustJSON(t, map[string]any{"values": map[string]any{"domains": "c.example"}, "if_match_sha256": sha})
	rec = scenReq(t, h, http.MethodPut, compPath("s", "sites", id), body, "1")
	require.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "conflict", errCode(t, rec))

	rec = scenReq(t, h, http.MethodDelete, compPath("s", "sites", id)+"?if_match_sha256="+sha, "", "1")
	require.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "conflict", errCode(t, rec))
}

func TestComponentsHTTP_ValidateWritesNothing(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	createCompScenario(t, h, "s", fmt.Sprintf("# base\npaths:\n  root: %q\n", root))
	scenFile := filepath.Join(storeDirFor(root, cfgPath), "scenarios", "s.yaml")
	before, err := os.ReadFile(scenFile)
	require.NoError(t, err)

	// A reverse_proxy without the required uri is invalid.
	body := mustJSON(t, map[string]any{"name": "rpv", "values": map[string]any{}})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/s/components/reverse_proxy/validate", body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var vr api.MgmtStoreValidateResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &vr))
	assert.False(t, vr.Valid)
	assert.NotEmpty(t, vr.Issues, "validate returns issues for an invalid value")

	after, err := os.ReadFile(scenFile)
	require.NoError(t, err)
	assert.Equal(t, before, after, "validate writes nothing")
}
