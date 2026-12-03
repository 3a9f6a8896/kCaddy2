package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- templates test helpers ---

func tmplSectionPath(section string) string {
	return "/engagements/default/templates/" + section
}

func tmplPath(section, name string) string {
	return "/engagements/default/templates/" + section + "/" + name
}

func createTemplate(t *testing.T, h http.Handler, section, body string) *httptest.ResponseRecorder {
	t.Helper()
	return scenReq(t, h, http.MethodPost, tmplSectionPath(section), body, "1")
}

func hasIssueCode(t *testing.T, rec *httptest.ResponseRecorder, code string) bool {
	t.Helper()
	var e api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	if e.Issues == nil {
		return false
	}
	for _, iss := range *e.Issues {
		if iss.Code == code {
			return true
		}
	}
	return false
}

func TestTemplatesHTTP_ListFreshEmptyNoStoreDir(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)

	rec := scenReq(t, h, http.MethodGet, "/engagements/default/templates?section=headers", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list api.MgmtStoreTemplateList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	assert.Empty(t, list.Data)

	_, statErr := os.Stat(storeDirFor(root, cfgPath))
	assert.True(t, os.IsNotExist(statErr), "a template list must not create the store dir")
}

func TestTemplatesHTTP_CRUDHeadersCommentSurvivesDeleteToTrash(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	dir := storeDirFor(root, cfgPath)
	file := filepath.Join(dir, "templates", "headers", "tpl.yaml")

	body := mustJSON(t, map[string]any{"name": "tpl", "note": "n", "values": map[string]any{
		"set": []string{"Server: a"}, "strip": []string{"X-Old"},
	}})
	rec := createTemplate(t, h, "headers", body)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created api.MgmtStoreTemplateDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "set:")
	assert.NotContains(t, string(raw), "helpers:", "the file holds only the bare mapping")

	// Add a comment to the untouched "strip" key, then update only "set".
	withComment := string(raw)
	withComment = strings.Replace(withComment, "strip:", "# keep me\nstrip:", 1)
	require.NoError(t, os.WriteFile(file, []byte(withComment), 0o600))
	commentSHA := scenSHA(withComment)

	put := mustJSON(t, map[string]any{"values": map[string]any{
		"set": []string{"Server: b"}, "strip": []string{"X-Old"},
	}, "if_match_sha256": commentSHA})
	rec = scenReq(t, h, http.MethodPut, tmplPath("headers", "tpl"), put, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var updated api.MgmtStoreTemplateDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &updated))

	after, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(after), "keep me", "a comment on an untouched key survives the update")
	assert.Contains(t, string(after), "Server: b", "the edited value is written")

	// Delete leaves a trash file with identical bytes.
	rec = scenReq(t, h, http.MethodDelete, tmplPath("headers", "tpl")+"?if_match_sha256="+updated.Sha256, "", "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var tr api.MgmtStoreTrashed
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &tr))
	require.Contains(t, tr.Trashed, "-template-")

	before, err := os.ReadFile(filepath.Join(dir, tr.Trashed))
	require.NoError(t, err)
	assert.Contains(t, string(before), "keep me", "the trash copy keeps the comment")
	_, statErr := os.Stat(file)
	assert.True(t, os.IsNotExist(statErr), "the template file is gone (moved, not copied)")
}

func TestTemplatesHTTP_CreateScopeAndXrefWarning(t *testing.T) {
	h, root, _, _ := scenEnv(t)
	_ = root

	// A headers fragment carrying a root-level key is out of scope.
	body := mustJSON(t, map[string]any{"name": "bad", "values": map[string]any{
		"set": []string{"A: b"}, "paths": map[string]any{"root": "/x"},
	}})
	rec := createTemplate(t, h, "headers", body)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.True(t, hasIssueCode(t, rec, "scope.out_of_scope"))

	// An empty fragment (no values) is scope.empty.
	rec = createTemplate(t, h, "headers", mustJSON(t, map[string]any{"name": "empty"}))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.True(t, hasIssueCode(t, rec, "scope.empty"))

	// A site referencing an unknown reverse proxy succeeds with xref.rpx as a warning.
	rec = createTemplate(t, h, "sites", mustJSON(t, map[string]any{"name": "shop", "values": map[string]any{
		"domains": "a.example", "reverse_proxy_template": "missing",
	}}))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var d api.MgmtStoreTemplateDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &d))
	assert.True(t, d.Valid, "a fragment xref is only a warning")
	found := false
	for _, iss := range d.Issues {
		if iss.Code == "xref.rpx" {
			found = true
		}
	}
	assert.True(t, found, "xref.rpx is returned as a warning")
}

func TestTemplatesHTTP_BadSectionAndBadName(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	// A non-templatable section (document) is 400 invalid_section.
	rec := createTemplate(t, h, "document", mustJSON(t, map[string]any{"name": "x", "values": map[string]any{}}))
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Equal(t, "invalid_section", errCode(t, rec))

	// An unknown section in a list query is 400 invalid_section.
	rec = scenReq(t, h, http.MethodGet, "/engagements/default/templates?section=nope", "", "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "invalid_section", errCode(t, rec))

	// Unsafe {templateName} values answer 400 (bad name) or 404 (no route match).
	for _, name := range []string{"..", "a.b"} {
		rec = scenReq(t, h, http.MethodGet, tmplPath("headers", name), "", "")
		assert.Contains(t, []int{http.StatusBadRequest, http.StatusNotFound}, rec.Code, name)
	}
	rec = scenReq(t, h, http.MethodGet, tmplPath("headers", "a/b"), "", "")
	assert.Equal(t, http.StatusNotFound, rec.Code, "a/b is two path segments, no route")
}

func TestTemplatesHTTP_DisableActiveWritesTemplateAndSyncsKcaddy(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	dir := storeDirFor(root, cfgPath)

	actContent := fmt.Sprintf("# cfg\npaths:\n  root: %q\nhelpers:\n  headers:\n    # my note\n    h1:\n      set:\n        - \"Server: nginx\"\n", root)
	createCompScenario(t, h, "act", actContent)
	act := mustJSON(t, map[string]any{"if_match_sha256": scenSHA(content)})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/act/activate", act, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := mustJSON(t, map[string]any{"if_match_sha256": scenSHA(actContent)})
	rec = scenReq(t, h, http.MethodPost, compPath("act", "headers", compID("headers", "h1"))+"/disable", body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var dr api.MgmtStoreDisableResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dr))
	assert.Equal(t, "h1", dr.Template.Name)

	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "act.yaml"))
	require.NoError(t, err)
	assert.NotContains(t, string(scen), "h1", "the component left the scenario")

	tpl, err := os.ReadFile(filepath.Join(dir, "templates", "headers", "h1.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(tpl), "my note", "the note becomes the template head comment")
	assert.Contains(t, string(tpl), "Server: nginx")

	kdata, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, scen, kdata, "the active scenario and kcaddy.yaml stay in sync")
}

func TestTemplatesHTTP_DisableReferencedExistsAndUnsafeName(t *testing.T) {
	h, root, _, _ := scenEnv(t)

	// Referenced: a site uses the header profile → 409 component_referenced.
	refContent := fmt.Sprintf("# h\npaths:\n  root: %q\nhelpers:\n  headers:\n    h1:\n      set:\n        - \"Server: nginx\"\nsites:\n  - sitename: s1\n    domains: a.example\n    headers_template: h1\n", root)
	sha := createCompScenario(t, h, "ref", refContent)
	body := mustJSON(t, map[string]any{"if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPost, compPath("ref", "headers", compID("headers", "h1"))+"/disable", body, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "component_referenced", errCode(t, rec))

	// Template already exists: create templates/headers/dup, then disable a dup component.
	require.Equal(t, http.StatusCreated, createTemplate(t, h, "headers",
		mustJSON(t, map[string]any{"name": "dup", "values": map[string]any{"set": []string{"A: b"}}})).Code)
	sha2 := createCompScenario(t, h, "ex", headersDoc(root, "dup"))
	body = mustJSON(t, map[string]any{"if_match_sha256": sha2})
	rec = scenReq(t, h, http.MethodPost, compPath("ex", "headers", compID("headers", "dup"))+"/disable", body, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "template_exists", errCode(t, rec))

	// Unsafe name: a site "shop.example" is not a valid template name.
	siteContent := fmt.Sprintf("# s\npaths:\n  root: %q\nsites:\n  - sitename: shop.example\n    domains: a.example\n", root)
	sha3 := createCompScenario(t, h, "site", siteContent)
	body = mustJSON(t, map[string]any{"if_match_sha256": sha3})
	rec = scenReq(t, h, http.MethodPost, compPath("site", "sites", compID("sites", "shop.example"))+"/disable", body, "1")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.True(t, hasIssueCode(t, rec, "template.name_unsafe"))

	// It succeeds once a safe template_name is supplied.
	body = mustJSON(t, map[string]any{"if_match_sha256": sha3, "template_name": "shop"})
	rec = scenReq(t, h, http.MethodPost, compPath("site", "sites", compID("sites", "shop.example"))+"/disable", body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestTemplatesHTTP_DisableCaddyfileFailsLintWritesNothing(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	dir := storeDirFor(root, cfgPath)

	content := fmt.Sprintf("# cf\npaths:\n  root: %q\nCaddyfile:\n  import_folders:\n    - sites-enabled\n  trusted_proxies:\n    ranges:\n      - 10.0.0.0/8\nhoneypot:\n  ip_source: client_ip\n", root)
	sha := createCompScenario(t, h, "s", content)

	body := mustJSON(t, map[string]any{"if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPost, compPath("s", "caddyfile", compID("caddyfile", "default"))+"/disable", body, "1")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.True(t, hasIssueCode(t, rec, "honeypot.client_ip_requires_trusted_proxies"))

	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "s.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(scen), "Caddyfile", "the scenario is untouched")
	_, statErr := os.Stat(filepath.Join(dir, "templates", "caddyfile", "default.yaml"))
	assert.True(t, os.IsNotExist(statErr), "no template was written")
}

func TestTemplatesHTTP_EnableConsumesTemplate(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	dir := storeDirFor(root, cfgPath)

	require.Equal(t, http.StatusCreated, createTemplate(t, h, "headers",
		mustJSON(t, map[string]any{"name": "tpl", "values": map[string]any{"set": []string{"Server: a"}}})).Code)
	sha := createCompScenario(t, h, "s", fmt.Sprintf("# b\npaths:\n  root: %q\n", root))

	body := mustJSON(t, map[string]any{"scenario": "s", "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPost, tmplPath("headers", "tpl")+"/enable", body, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var res api.MgmtStoreEnableResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
	assert.Equal(t, "tpl", res.Component.Name)
	require.Contains(t, res.Trashed, "-template-")

	_, err := os.ReadFile(filepath.Join(dir, res.Trashed))
	require.NoError(t, err, "the trashed template file exists")

	rec = scenReq(t, h, http.MethodGet, "/engagements/default/templates?section=headers", "", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var list api.MgmtStoreTemplateList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	assert.Empty(t, list.Data, "the template is gone from the list")

	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "s.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(scen), "tpl", "the object is in the scenario")
}

func TestTemplatesHTTP_EnableMissingXrefAndExists(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)
	dir := storeDirFor(root, cfgPath)

	// A site template whose reverse proxy is missing in the target scenario is 422.
	require.Equal(t, http.StatusCreated, createTemplate(t, h, "sites",
		mustJSON(t, map[string]any{"name": "shop", "values": map[string]any{
			"domains": "a.example", "reverse_proxy_template": "missingrp",
		}})).Code)
	sha := createCompScenario(t, h, "s", fmt.Sprintf("# b\npaths:\n  root: %q\n", root))
	body := mustJSON(t, map[string]any{"scenario": "s", "if_match_sha256": sha})
	rec := scenReq(t, h, http.MethodPost, tmplPath("sites", "shop")+"/enable", body, "1")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.True(t, hasIssueCode(t, rec, "xref.rpx"))

	rec = scenReq(t, h, http.MethodGet, tmplPath("sites", "shop"), "", "")
	require.Equal(t, http.StatusOK, rec.Code, "the template is untouched")
	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "s.yaml"))
	require.NoError(t, err)
	assert.NotContains(t, string(scen), "sitename", "nothing was written to the scenario")

	// Enabling a name that already exists is 409 component_exists.
	require.Equal(t, http.StatusCreated, createTemplate(t, h, "headers",
		mustJSON(t, map[string]any{"name": "ex", "values": map[string]any{"set": []string{"A: b"}}})).Code)
	sha2 := createCompScenario(t, h, "s2", headersDoc(root, "ex"))
	body = mustJSON(t, map[string]any{"scenario": "s2", "if_match_sha256": sha2})
	rec = scenReq(t, h, http.MethodPost, tmplPath("headers", "ex")+"/enable", body, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "component_exists", errCode(t, rec))
}

func TestTemplatesHTTP_ConcurrencyGuards(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)

	sha := createCompScenario(t, h, "s", headersDoc(root, "h1"))
	disable := compPath("s", "headers", compID("headers", "h1")) + "/disable"

	// Stale token is 409 conflict.
	rec := scenReq(t, h, http.MethodPost, disable, mustJSON(t, map[string]any{"if_match_sha256": "stale"}), "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "conflict", errCode(t, rec))

	// Missing X-KCaddy-Mgmt-Action header is 403.
	rec = scenReq(t, h, http.MethodPost, disable, mustJSON(t, map[string]any{"if_match_sha256": sha}), "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Equal(t, "forbidden", errCode(t, rec))

	// Active drift on the active scenario is 409 active_drift.
	actContent := headersDoc(root, "g1")
	createCompScenario(t, h, "act", actContent)
	act := mustJSON(t, map[string]any{"if_match_sha256": scenSHA(content)})
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/act/activate", act, "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, os.WriteFile(cfgPath, []byte(actContent+"force_rebuild: true\n"), 0o600))

	rec = scenReq(t, h, http.MethodPost, compPath("act", "headers", compID("headers", "g1"))+"/disable",
		mustJSON(t, map[string]any{"if_match_sha256": scenSHA(actContent)}), "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "active_drift", errCode(t, rec))
}
