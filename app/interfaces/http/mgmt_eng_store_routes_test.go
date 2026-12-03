package httpapi_test

import (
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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const (
	engStoreE         = "/engagements/default"
	engStoreScenario  = engStoreE + "/scenarios/base"
	engStoreComponent = engStoreScenario + "/components/headers/3f0e6c1a-6f0b-4c53-9a3e-2b1f4d5e6a7b"
	engStoreTemplate  = engStoreE + "/templates/headers/tpl_a"
	engStoreBodyLimit = 2 << 20
)

// engStoreRoute is one operation of the engagement scenario store contract.
// body is a valid request body; empty means the operation takes none.
type engStoreRoute struct {
	op, method, path, body string
	mutating               bool
}

var engStoreRoutes = []engStoreRoute{
	{op: "getMgmtConfigCatalog", method: http.MethodGet, path: "/config/catalog"},
	{op: "listMgmtConfigStarters", method: http.MethodGet, path: "/config/starters"},

	{op: "listMgmtStoreScenarios", method: http.MethodGet, path: engStoreE + "/scenarios?limit=10"},
	{op: "createMgmtStoreScenario", method: http.MethodPost, path: engStoreE + "/scenarios", body: `{"name":"base"}`, mutating: true},
	{op: "validateMgmtStoreScenario", method: http.MethodPost, path: engStoreE + "/scenarios/validate", body: `{"content":"paths: {}\n"}`},
	{op: "adoptMgmtStoreScenario", method: http.MethodPost, path: engStoreE + "/scenarios/adopt", body: `{"if_match_sha256":"abc"}`, mutating: true},
	{op: "getMgmtStoreScenario", method: http.MethodGet, path: engStoreScenario},
	{op: "putMgmtStoreScenario", method: http.MethodPut, path: engStoreScenario, body: `{"content":"paths: {}\n","if_match_sha256":"abc"}`, mutating: true},
	{op: "renameMgmtStoreScenario", method: http.MethodPatch, path: engStoreScenario, body: `{"name":"next","if_match_sha256":"abc"}`, mutating: true},
	{op: "deleteMgmtStoreScenario", method: http.MethodDelete, path: engStoreScenario + "?if_match_sha256=abc", mutating: true},
	{op: "activateMgmtStoreScenario", method: http.MethodPost, path: engStoreScenario + "/activate", body: `{}`, mutating: true},

	{op: "listMgmtStoreComponents", method: http.MethodGet, path: engStoreScenario + "/components?section=headers"},
	{op: "createMgmtStoreComponent", method: http.MethodPost, path: engStoreScenario + "/components/headers", body: `{"name":"h1","if_match_sha256":"abc"}`, mutating: true},
	{op: "validateMgmtStoreComponent", method: http.MethodPost, path: engStoreScenario + "/components/headers/validate", body: `{"values":{}}`},
	{op: "getMgmtStoreComponent", method: http.MethodGet, path: engStoreComponent},
	{op: "putMgmtStoreComponent", method: http.MethodPut, path: engStoreComponent, body: `{"values":{},"if_match_sha256":"abc"}`, mutating: true},
	{op: "deleteMgmtStoreComponent", method: http.MethodDelete, path: engStoreComponent + "?if_match_sha256=abc", mutating: true},
	{op: "disableMgmtStoreComponent", method: http.MethodPost, path: engStoreComponent + "/disable", body: `{"if_match_sha256":"abc"}`, mutating: true},

	{op: "listMgmtStoreTemplates", method: http.MethodGet, path: engStoreE + "/templates?section=headers"},
	{op: "createMgmtStoreTemplate", method: http.MethodPost, path: engStoreE + "/templates/headers", body: `{"name":"tpl_a"}`, mutating: true},
	{op: "validateMgmtStoreTemplate", method: http.MethodPost, path: engStoreE + "/templates/headers/validate", body: `{"values":{}}`},
	{op: "getMgmtStoreTemplate", method: http.MethodGet, path: engStoreTemplate},
	{op: "putMgmtStoreTemplate", method: http.MethodPut, path: engStoreTemplate, body: `{"values":{},"if_match_sha256":"abc"}`, mutating: true},
	{op: "deleteMgmtStoreTemplate", method: http.MethodDelete, path: engStoreTemplate + "?if_match_sha256=abc", mutating: true},
	{op: "enableMgmtStoreTemplate", method: http.MethodPost, path: engStoreTemplate + "/enable", body: `{"scenario":"base","if_match_sha256":"abc"}`, mutating: true},
}

// engStoreImplemented reports whether an operation is implemented (S10/S14/S15)
// rather than a 501 stub. These routes answer with real responses, so the
// stub-shaped assertions below skip them; their behaviour is pinned in
// mgmt_eng_scenarios_test.go and mgmt_config_catalog_test.go.
func engStoreImplemented(op string) bool {
	switch op {
	case "listMgmtStoreScenarios", "getMgmtStoreScenario", "createMgmtStoreScenario",
		"putMgmtStoreScenario", "renameMgmtStoreScenario", "deleteMgmtStoreScenario",
		"activateMgmtStoreScenario", "adoptMgmtStoreScenario",
		// S14: config catalogue, starters and scenario validate.
		"getMgmtConfigCatalog", "listMgmtConfigStarters", "validateMgmtStoreScenario",
		// S18: components.
		"listMgmtStoreComponents", "createMgmtStoreComponent", "validateMgmtStoreComponent",
		"getMgmtStoreComponent", "putMgmtStoreComponent", "deleteMgmtStoreComponent",
		// S22: disable, templates CRUD, validate and enable.
		"disableMgmtStoreComponent",
		"listMgmtStoreTemplates", "createMgmtStoreTemplate", "validateMgmtStoreTemplate",
		"getMgmtStoreTemplate", "putMgmtStoreTemplate", "deleteMgmtStoreTemplate",
		"enableMgmtStoreTemplate":
		return true
	}
	return false
}

func engStoreServer(t *testing.T, cfg *config.Config) http.Handler {
	t.Helper()
	root := t.TempDir()
	t.Setenv("KCADDY_ROOT", root)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("paths:\n  root: "+root+"\n"), 0o600))
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)
	return httpapi.NewWithMgmt(cfg, zap.NewNop(), svc).Handler()
}

// engStoreDo sends one request and returns the status plus the MgmtStoreError code and message.
// action is the X-KCaddy-Mgmt-Action header value; empty omits the header.
// edit, when given, changes the request just before it is sent.
func engStoreDo(t *testing.T, h http.Handler, method, path, body, action string, edit ...func(*http.Request)) (status int, code, message string) {
	t.Helper()
	req := mgmtReq(method, "/api/v1/mgmt"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if action != "" {
		req.Header.Set("X-KCaddy-Mgmt-Action", action)
	}
	for _, fn := range edit {
		fn(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), "%s %s: body %q", method, path, rec.Body.String())
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	return rec.Code, out.Error.Code, out.Error.Message
}

func TestMgmtEngStore_EveryRouteReachesItsOwnStub(t *testing.T) {
	h := engStoreServer(t, teamConfig(t))

	seen := map[string]bool{}
	for _, rt := range engStoreRoutes {
		seen[rt.op] = true
		t.Run(rt.op, func(t *testing.T) {
			if engStoreImplemented(rt.op) {
				t.Skip("implemented in S10; see mgmt_eng_scenarios_test.go")
			}
			status, code, message := engStoreDo(t, h, rt.method, rt.path, rt.body, "1")
			assert.Equal(t, http.StatusNotImplemented, status)
			assert.Equal(t, "not_implemented", code)
			assert.Equal(t, rt.op, message)
		})
	}
	assert.Len(t, seen, 25, "the contract has 25 distinct operations")
}

func TestMgmtEngStore_StaticLiteralsWinOverParams(t *testing.T) {
	h := engStoreServer(t, teamConfig(t))

	// templates validate is implemented (S22): the literal must win over
	// {templateName}, so POST .../templates/headers/validate reaches the validate
	// handler (200) rather than the get/put param route.
	tvstatus, _, _ := engStoreDo(t, h, http.MethodPost, engStoreE+"/templates/headers/validate", `{"values":{}}`, "1")
	assert.Equal(t, http.StatusOK, tvstatus)

	// component validate is implemented (S18): the literal must win over
	// {componentId}, so POST .../components/headers/validate reaches the validate
	// handler (200 on the virtual default scenario) rather than a param route.
	cstatus, _, _ := engStoreDo(t, h, http.MethodPost, engStoreE+"/scenarios/default/components/headers/validate", `{"values":{}}`, "1")
	assert.Equal(t, http.StatusOK, cstatus)

	// scenarios/validate is implemented (S14): the literal must still win over
	// {scenarioName}, so the POST reaches the validate handler (200) rather than a
	// param route (404/405).
	vstatus, _, _ := engStoreDo(t, h, http.MethodPost, engStoreE+"/scenarios/validate", `{"content":"paths: {}\n"}`, "1")
	assert.Equal(t, http.StatusOK, vstatus)

	// adopt is implemented (S15): the literal must still win over {scenarioName},
	// so POST .../scenarios/adopt reaches the adopt handler (stale token → 409
	// conflict) rather than 404/405 from a param route.
	status, code, _ := engStoreDo(t, h, http.MethodPost, engStoreE+"/scenarios/adopt", `{"if_match_sha256":"abc"}`, "1")
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "conflict", code)
}

func TestMgmtEngStore_MutationsRequireActionHeader(t *testing.T) {
	h := engStoreServer(t, teamConfig(t))

	mutating := 0
	for _, rt := range engStoreRoutes {
		t.Run(rt.op, func(t *testing.T) {
			status, code, message := engStoreDo(t, h, rt.method, rt.path, rt.body, "")
			if !rt.mutating {
				if engStoreImplemented(rt.op) {
					// GET list/get need no header and answer with real responses.
					return
				}
				// GET routes and the three validate routes need no header.
				assert.Equal(t, http.StatusNotImplemented, status)
				assert.Equal(t, rt.op, message)
				return
			}
			mutating++
			assert.Equal(t, http.StatusForbidden, status)
			assert.Equal(t, "forbidden", code)
			assert.NotEqual(t, rt.op, message, "guard must answer before the stub runs")

			status, code, _ = engStoreDo(t, h, rt.method, rt.path, rt.body, "true")
			assert.Equal(t, http.StatusForbidden, status, "header must equal 1")
			assert.Equal(t, "forbidden", code)
		})
	}
	assert.Equal(t, 14, mutating)
}

func TestMgmtEngStore_PublicBindBlocksMutations(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtControl = false
	h := engStoreServer(t, cfg)

	for _, rt := range engStoreRoutes {
		t.Run(rt.op, func(t *testing.T) {
			status, code, message := engStoreDo(t, h, rt.method, rt.path, rt.body, "1")
			if !rt.mutating {
				if engStoreImplemented(rt.op) {
					// GET list/get are not behind the control-bind gate.
					return
				}
				assert.Equal(t, http.StatusNotImplemented, status)
				assert.Equal(t, rt.op, message)
				return
			}
			assert.Equal(t, http.StatusForbidden, status)
			assert.Equal(t, "mgmt_control_bind_required", code)

			// The header check runs before the bind gate.
			status, code, _ = engStoreDo(t, h, rt.method, rt.path, rt.body, "")
			assert.Equal(t, http.StatusForbidden, status)
			assert.Equal(t, "forbidden", code)
		})
	}
}

func TestMgmtEngStore_OversizeBodyIs413(t *testing.T) {
	h := engStoreServer(t, teamConfig(t))
	const prefix, suffix = `{"content":"`, `"}`
	atLimit := prefix + strings.Repeat("a", engStoreBodyLimit-len(prefix)-len(suffix)) + suffix
	require.Len(t, atLimit, engStoreBodyLimit)
	overLimit := prefix + strings.Repeat("a", engStoreBodyLimit-len(prefix)-len(suffix)+1) + suffix

	withBody := 0
	for _, rt := range engStoreRoutes {
		if rt.body == "" {
			continue
		}
		withBody++
		t.Run(rt.op, func(t *testing.T) {
			status, code, _ := engStoreDo(t, h, rt.method, rt.path, overLimit, "1")
			assert.Equal(t, http.StatusRequestEntityTooLarge, status)
			assert.Equal(t, "payload_too_large", code)

			if engStoreImplemented(rt.op) {
				// A 2 MiB body reaches the real handler, not a stub.
				return
			}
			status, _, message := engStoreDo(t, h, rt.method, rt.path, atLimit, "1")
			assert.Equal(t, http.StatusNotImplemented, status, "a body of exactly 2 MiB is accepted")
			assert.Equal(t, rt.op, message)
		})
	}
	assert.Equal(t, 14, withBody, "every POST, PUT and PATCH route decodes a body")
}

func TestMgmtEngStore_MalformedJSONIs400(t *testing.T) {
	h := engStoreServer(t, teamConfig(t))

	for _, rt := range engStoreRoutes {
		if rt.body == "" {
			continue
		}
		t.Run(rt.op, func(t *testing.T) {
			status, code, _ := engStoreDo(t, h, rt.method, rt.path, `{"name":`, "1")
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "bad_request", code)
		})
	}
}

// The mgmt Host/Origin guard sits above the store routes; this pins that it covers every one.
func TestMgmtEngStore_HostOriginGuardCoversEveryRoute(t *testing.T) {
	h := engStoreServer(t, teamConfig(t))

	for name, edit := range map[string]func(*http.Request){
		"bad_host":   func(r *http.Request) { r.Host = "evil.example:7770" },
		"bad_origin": func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
	} {
		for _, rt := range engStoreRoutes {
			t.Run(name+"/"+rt.op, func(t *testing.T) {
				// Valid action header and body, so only the Host/Origin policy can refuse.
				status, code, message := engStoreDo(t, h, rt.method, rt.path, rt.body, "1", edit)
				assert.Equal(t, http.StatusForbidden, status)
				assert.Equal(t, "forbidden", code)
				assert.NotEqual(t, rt.op, message, "guard must answer before the stub runs")
			})
		}
	}
}
