package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func scenSHA(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// materialiseDefault issues one create so the default scenario is written to disk
// and marked active (its content equals the engagement's kcaddy.yaml).
func materialiseDefault(t *testing.T, h http.Handler) {
	t.Helper()
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", `{"name":"seed"}`, "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
}

// headersDoc builds a jail-clean scenario with one header profile per name.
func headersDoc(root string, names ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# headers config\npaths:\n  root: %q\nhelpers:\n  headers:\n", root)
	for _, n := range names {
		fmt.Fprintf(&b, "    %s:\n      set:\n        - \"Server: nginx\"\n", n)
	}
	return b.String()
}

func TestScenariosHTTP_SaveActiveBothFilesInSync(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	materialiseDefault(t, h)

	newBody := content + "force_rebuild: true\n"
	body, _ := json.Marshal(map[string]string{"content": newBody, "if_match_sha256": scenSHA(content)})
	rec := scenReq(t, h, http.MethodPut, "/engagements/default/scenarios/default", string(body), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var detail api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	assert.True(t, detail.Active)
	require.NotNil(t, detail.InSync)
	assert.True(t, *detail.InSync)

	dir := storeDirFor(root, cfgPath)
	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "default.yaml"))
	require.NoError(t, err)
	kdata, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, newBody, string(scen))
	assert.Equal(t, scen, kdata, "scenario and kcaddy.yaml are byte-equal after an active save")
}

func TestScenariosHTTP_SaveInactiveLeavesKcaddyUnchanged(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	// Create "s" (inactive); "default" is materialised active.
	cbody, _ := json.Marshal(map[string]string{"name": "s", "content": content})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", string(cbody), "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	before, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	newBody := content + "force_rebuild: true\n"
	pbody, _ := json.Marshal(map[string]string{"content": newBody, "if_match_sha256": created.Sha256})
	rec = scenReq(t, h, http.MethodPut, "/engagements/default/scenarios/s", string(pbody), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "kcaddy.yaml is byte-identical after an inactive save")
	_ = root
}

func TestScenariosHTTP_SaveInvalidAndDuplicateKeyAre422(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	materialiseDefault(t, h)
	token := scenSHA(content)

	for _, bad := range []string{
		"bogus_root_key: 1\n",
		"Caddyfile:\n  import_folders:\n    - sites-enabled\n  encode: gzip\n  encode: zstd\n",
	} {
		body, _ := json.Marshal(map[string]string{"content": bad, "if_match_sha256": token})
		rec := scenReq(t, h, http.MethodPut, "/engagements/default/scenarios/default", string(body), "1")
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		var e api.MgmtStoreError
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
		assert.Equal(t, "validation_failed", e.Error.Code)
	}

	scen, err := os.ReadFile(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "default.yaml"))
	require.NoError(t, err)
	assert.Equal(t, content, string(scen), "an invalid save writes nothing")
}

func TestScenariosHTTP_StaleTokensAre409Conflict(t *testing.T) {
	h, _, _, _ := scenEnv(t)
	materialiseDefault(t, h)

	cases := []struct{ method, path, body string }{
		{http.MethodPut, "/engagements/default/scenarios/default", `{"content":"force_rebuild: true\n","if_match_sha256":"stale"}`},
		{http.MethodPatch, "/engagements/default/scenarios/default", `{"name":"renamed","if_match_sha256":"stale"}`},
		{http.MethodDelete, "/engagements/default/scenarios/default?if_match_sha256=stale", ""},
		{http.MethodPost, "/engagements/default/scenarios/default/activate", `{"if_match_sha256":"stale"}`},
		{http.MethodPost, "/engagements/default/scenarios/adopt", `{"if_match_sha256":"stale"}`},
	}
	for _, c := range cases {
		rec := scenReq(t, h, c.method, c.path, c.body, "1")
		require.Equal(t, http.StatusConflict, rec.Code, "%s %s: %s", c.method, c.path, rec.Body.String())
		var e api.MgmtStoreError
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
		assert.Equal(t, "conflict", e.Error.Code, "%s %s", c.method, c.path)
	}
}

func TestScenariosHTTP_DriftViaLegacyPUT(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	materialiseDefault(t, h)
	dir := storeDirFor(root, cfgPath)

	// Legacy PUT changes kcaddy.yaml out of band.
	drifted := content + "force_rebuild: true\n"
	lp, _ := json.Marshal(map[string]any{"content": drifted, "if_match_sha256": scenSHA(content)})
	rec := scenReq(t, h, http.MethodPut, "/engagements/default/config/kcaddy", string(lp), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// GET shows the active row out of sync.
	assert.False(t, *activeRowInSync(t, h), "active row is out of sync after an out-of-band edit")

	// PUT and PATCH on the active scenario answer 409 active_drift.
	put, _ := json.Marshal(map[string]string{"content": drifted, "if_match_sha256": scenSHA(content)})
	rec = scenReq(t, h, http.MethodPut, "/engagements/default/scenarios/default", string(put), "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "active_drift", errCode(t, rec))

	patch, _ := json.Marshal(map[string]string{"name": "renamed", "if_match_sha256": scenSHA(content)})
	rec = scenReq(t, h, http.MethodPatch, "/engagements/default/scenarios/default", string(patch), "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "active_drift", errCode(t, rec))

	// Activate re-applies the active scenario and backs up the drifted kcaddy.yaml.
	act, _ := json.Marshal(map[string]any{"if_match_sha256": scenSHA(drifted)})
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/default/activate", string(act), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var ar api.MgmtStoreActivateResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ar))
	require.NotNil(t, ar.Backup)
	assert.Contains(t, *ar.Backup, "-kcaddy-")
	bk, err := os.ReadFile(filepath.Join(dir, *ar.Backup))
	require.NoError(t, err)
	assert.Equal(t, drifted, string(bk), "activate backup holds the drifted kcaddy.yaml bytes")

	// A fresh drift, then adopt makes the scenario equal to kcaddy.yaml.
	drifted2 := content + "force_rebuild: false\n"
	lp2, _ := json.Marshal(map[string]any{"content": drifted2, "if_match_sha256": scenSHA(content)})
	rec = scenReq(t, h, http.MethodPut, "/engagements/default/config/kcaddy", string(lp2), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	adopt, _ := json.Marshal(map[string]any{"if_match_sha256": scenSHA(drifted2)})
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/adopt", string(adopt), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var ad api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ad))
	require.NotNil(t, ad.Backup)
	bk2, err := os.ReadFile(filepath.Join(dir, *ad.Backup))
	require.NoError(t, err)
	assert.Equal(t, content, string(bk2), "adopt backup holds the scenario's previous bytes")
	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "default.yaml"))
	require.NoError(t, err)
	assert.Equal(t, drifted2, string(scen), "adopt makes the scenario equal to kcaddy.yaml")
}

func TestScenariosHTTP_ActivateDuplicateKeyWarns(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	materialiseDefault(t, h)
	// A scenario imported out of band with a duplicate key (otherwise valid).
	dup := "Caddyfile:\n  import_folders:\n    - sites-enabled\n  encode: gzip\n  encode: zstd\n"
	require.NoError(t, os.WriteFile(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "dup.yaml"), []byte(dup), 0o600))

	act, _ := json.Marshal(map[string]any{"if_match_sha256": scenSHA(content)})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/dup/activate", string(act), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var ar api.MgmtStoreActivateResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ar))
	warned := false
	for _, iss := range ar.Issues {
		if iss.Code == "yaml.duplicate_key" {
			warned = true
			assert.Equal(t, api.MgmtLintIssueSeverityWarning, iss.Severity)
		}
	}
	assert.True(t, warned, "the duplicate key is returned as a warning in issues")
}

func TestScenariosHTTP_SaveDropsObjectReturnsRemovedAndBackup(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)

	both := headersDoc(root, "profa", "profb")
	cbody, _ := json.Marshal(map[string]string{"name": "s", "content": both})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", string(cbody), "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))

	one := headersDoc(root, "profa")
	pbody, _ := json.Marshal(map[string]string{"content": one, "if_match_sha256": created.Sha256})
	rec = scenReq(t, h, http.MethodPut, "/engagements/default/scenarios/s", string(pbody), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var saved api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &saved))
	require.NotNil(t, saved.Removed)
	require.Len(t, *saved.Removed, 1)
	assert.Equal(t, "profb", (*saved.Removed)[0].Name)
	assert.Equal(t, api.MgmtConfigSectionId("headers"), (*saved.Removed)[0].Section)
	require.NotNil(t, saved.Backup)
	bk, err := os.ReadFile(filepath.Join(storeDirFor(root, cfgPath), *saved.Backup))
	require.NoError(t, err)
	assert.Equal(t, created.Content, string(bk))

	// A save that drops nothing creates no backup.
	rec = scenReq(t, h, http.MethodPut, "/engagements/default/scenarios/s",
		mustJSON(t, map[string]string{"content": one, "if_match_sha256": saved.Sha256}), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var saved2 api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &saved2))
	assert.Nil(t, saved2.Backup)
	assert.Nil(t, saved2.Removed)
}

func TestScenariosHTTP_DeleteActiveConflictOtherTrashed(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	materialiseDefault(t, h) // creates inactive "seed" and active "default"

	// DELETE of the active scenario (correct token) answers 409 scenario_active.
	rec := scenReq(t, h, http.MethodDelete,
		"/engagements/default/scenarios/default?if_match_sha256="+scenSHA(content), "", "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "scenario_active", errCode(t, rec))

	// DELETE of another scenario moves it to .trash and drops it from the list.
	rec = scenReq(t, h, http.MethodGet, "/engagements/default/scenarios/seed", "", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var seed api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &seed))

	rec = scenReq(t, h, http.MethodDelete,
		"/engagements/default/scenarios/seed?if_match_sha256="+seed.Sha256, "", "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var tr api.MgmtStoreTrashed
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &tr))
	require.NotEmpty(t, tr.Trashed)
	moved, err := os.ReadFile(filepath.Join(storeDirFor(root, cfgPath), tr.Trashed))
	require.NoError(t, err)
	assert.Equal(t, seed.Content, string(moved), "trashed file holds identical bytes")

	rec = scenReq(t, h, http.MethodGet, "/engagements/default/scenarios", "", "")
	var list api.MgmtStoreScenarioList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	for _, row := range list.Data {
		assert.NotEqual(t, "seed", row.Name, "the deleted scenario no longer appears")
	}
}

func TestScenariosHTTP_FaultInjection500AndRecovery(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)
	materialiseDefault(t, h)
	dir := storeDirFor(root, cfgPath)

	restore := scenariostore.SetActiveCopyFailpointForTest(cfgPath, func() error {
		return errors.New("induced active-copy failure")
	})

	newBody := content + "force_rebuild: true\n"
	pbody, _ := json.Marshal(map[string]string{"content": newBody, "if_match_sha256": scenSHA(content)})
	rec := scenReq(t, h, http.MethodPut, "/engagements/default/scenarios/default", string(pbody), "1")
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	var e api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	assert.Equal(t, "active_copy_failed", e.Error.Code)
	require.NotNil(t, e.ScenarioSaved)
	assert.True(t, *e.ScenarioSaved)

	assert.False(t, *activeRowInSync(t, h), "active row is out of sync after a failed active copy")

	var stt struct {
		Pending *struct {
			Op string `json:"op"`
			To string `json:"to"`
		} `json:"pending"`
	}
	stateRaw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(stateRaw, &stt))
	require.NotNil(t, stt.Pending)
	assert.Equal(t, "save-active", stt.Pending.Op)
	assert.Equal(t, "default", stt.Pending.To)

	restore()
	// The next mutating call first completes the copy and clears the record.
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", `{"name":"trig"}`, "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	scen, err := os.ReadFile(filepath.Join(dir, "scenarios", "default.yaml"))
	require.NoError(t, err)
	kdata, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, scen, kdata, "recovery completed the active copy")
	var stt2 struct {
		Pending json.RawMessage `json:"pending"`
	}
	stateRaw, err = os.ReadFile(filepath.Join(dir, "state.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(stateRaw, &stt2))
	assert.True(t, len(stt2.Pending) == 0 || string(stt2.Pending) == "null", "pending cleared after recovery")
}

func TestScenariosHTTP_ActivateNeverContactsDaemonPendingReload(t *testing.T) {
	h, _, cfgPath, content := scenEnv(t)
	materialiseDefault(t, h)

	// A fake kcaddyd: Status answers; every control route fails. Activation must
	// still succeed, and pending_reload must come from the fake's status sha.
	sock := startFakeDaemon(t, cfgPath, "0000000000000000000000000000000000000000000000000000000000000000")
	attach, _ := json.Marshal(map[string]string{"mode": "attach", "socket_path": sock})
	rec := scenReq(t, h, http.MethodPost, "/engagements/default/process", string(attach), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	act, _ := json.Marshal(map[string]any{"if_match_sha256": scenSHA(content)})
	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios/default/activate", string(act), "1")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var ar api.MgmtStoreActivateResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ar))
	require.NotNil(t, ar.PendingReload, "pending_reload is computed from the daemon status")
	assert.True(t, *ar.PendingReload, "the fake's status sha differs, so a reload is pending")
}

// startFakeDaemon serves a unix-socket control endpoint that answers /status with
// configPath and configSHA and fails every other route, so activation success
// proves the store never issues a control call. It returns the socket path.
func startFakeDaemon(t *testing.T, configPath, configSHA string) string {
	t.Helper()
	// Short base dir keeps the unix socket path under the sun_path limit; create it
	// so the test doesn't depend on another process having made it.
	base := filepath.Join(os.Getenv("HOME"), ".cache", "gotmp")
	require.NoError(t, os.MkdirAll(base, 0o700))
	dir, err := os.MkdirTemp(base, "sk")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "d.sock")

	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)

	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"state":         "running",
			"config_path":   configPath,
			"config_sha256": configSHA,
			"kcaddyd_pid":   4321,
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "control unavailable", http.StatusInternalServerError)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

func activeRowInSync(t *testing.T, h http.Handler) *bool {
	t.Helper()
	rec := scenReq(t, h, http.MethodGet, "/engagements/default/scenarios", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list api.MgmtStoreScenarioList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	for _, row := range list.Data {
		if row.Active {
			require.NotNil(t, row.InSync, "active row carries in_sync")
			return row.InSync
		}
	}
	t.Fatal("no active scenario row")
	return nil
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var e api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	return e.Error.Code
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

// scenEnv builds a server whose default engagement has a kcaddy.yaml, keeping all
// engagement state in isolated scratch dirs.
func scenEnv(t *testing.T) (h http.Handler, root, cfgPath, content string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("KCADDY_ROOT", root)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfgPath = filepath.Join(root, "kcaddy.yaml")
	content = "# base config\npaths:\n  root: \"" + root + "\"\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)
	return httpapi.NewWithMgmt(teamConfig(t), zap.NewNop(), svc).Handler(), root, cfgPath, content
}

// storeDirFor mirrors engagement.Manager.Dir for the default engagement.
func storeDirFor(root, cfgPath string) string {
	abs, _ := filepath.Abs(cfgPath)
	sum := sha256.Sum256([]byte(filepath.Clean(abs)))
	return filepath.Join(root, "engagements", "default-"+hex.EncodeToString(sum[:])[:8])
}

func scenReq(t *testing.T, h http.Handler, method, path, body, action string) *httptest.ResponseRecorder {
	t.Helper()
	req := mgmtReq(method, "/api/v1/mgmt"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if action != "" {
		req.Header.Set("X-KCaddy-Mgmt-Action", action)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestScenariosHTTP_NoWriteOnGet(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)

	before, err := os.Stat(cfgPath)
	require.NoError(t, err)

	rec := scenReq(t, h, http.MethodGet, "/engagements/default/scenarios", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var list api.MgmtStoreScenarioList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Len(t, list.Data, 1)
	assert.Equal(t, "default", list.Data[0].Name)
	assert.True(t, list.Data[0].Virtual)
	assert.True(t, list.Data[0].Active)
	require.NotNil(t, list.Data[0].InSync)
	assert.True(t, *list.Data[0].InSync)

	rec = scenReq(t, h, http.MethodGet, "/engagements/default/scenarios/default", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var detail api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	assert.Equal(t, content, detail.Content)

	_, statErr := os.Stat(storeDirFor(root, cfgPath))
	assert.True(t, os.IsNotExist(statErr), "GET must not create the store dir")

	after, err := os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, before.ModTime(), after.ModTime(), "kcaddy.yaml mtime unchanged")
}

func TestScenariosHTTP_CreatePersists(t *testing.T) {
	h, root, cfgPath, content := scenEnv(t)

	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", `{"name":"base"}`, "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var detail api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	assert.Equal(t, "base", detail.Name)
	assert.False(t, detail.Active)

	dir := storeDirFor(root, cfgPath)
	gotDefault, err := os.ReadFile(filepath.Join(dir, "scenarios", "default.yaml"))
	require.NoError(t, err)
	assert.Equal(t, content, string(gotDefault))
	assert.FileExists(t, filepath.Join(dir, "scenarios", "base.yaml"))

	state, err := os.ReadFile(filepath.Join(dir, "state.json"))
	require.NoError(t, err)
	var st struct {
		Active string `json:"active"`
	}
	require.NoError(t, json.Unmarshal(state, &st))
	assert.Equal(t, "default", st.Active)

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, content, string(after), "kcaddy.yaml is never modified")
}

func TestScenariosHTTP_InvalidDocumentIs422(t *testing.T) {
	h, root, cfgPath, _ := scenEnv(t)

	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios",
		`{"name":"bad","content":"bogus_root_key: 1\n"}`, "1")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	var errBody api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))
	assert.Equal(t, "validation_failed", errBody.Error.Code)
	require.NotNil(t, errBody.Issues)
	require.NotEmpty(t, *errBody.Issues)
	positioned := false
	for _, iss := range *errBody.Issues {
		if iss.Line != nil && iss.Column != nil {
			positioned = true
		}
	}
	assert.True(t, positioned, "issues carry line and column")

	_, statErr := os.Stat(filepath.Join(storeDirFor(root, cfgPath), "scenarios", "bad.yaml"))
	assert.True(t, os.IsNotExist(statErr), "an invalid document creates no scenario file")
}

func TestScenariosHTTP_MutationNeedsActionHeader(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", `{"name":"x"}`, "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	var errBody api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))
	assert.Equal(t, "forbidden", errBody.Error.Code)
}

func TestScenariosHTTP_ImportSanitisedWarns(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	// JSON-encode BOM, a zero-width space and CRLF inside the content string. The
	// document stays jail-clean by using force_rebuild rather than a paths.root.
	bom := string(rune(0xFEFF))
	zwsp := string(rune(0x200B))
	body, err := json.Marshal(map[string]string{
		"name":    "imp",
		"content": bom + "# note" + zwsp + "\nforce_rebuild: false\r\n",
	})
	require.NoError(t, err)

	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", string(body), "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var detail api.MgmtStoreScenarioDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &detail))
	assert.NotContains(t, detail.Content, bom)
	assert.NotContains(t, detail.Content, "\r")

	warned := false
	for _, iss := range detail.Issues {
		if iss.Code == "doc.control_chars" {
			warned = true
		}
	}
	assert.True(t, warned, "the response carries a doc.control_chars warning")
}

func TestScenariosHTTP_NameRules(t *testing.T) {
	h, _, _, _ := scenEnv(t)

	rec := scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", `{"name":"../x"}`, "1")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	var errBody api.MgmtStoreError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))
	assert.Equal(t, "invalid_name", errBody.Error.Code)

	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", `{"name":"foo"}`, "1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	rec = scenReq(t, h, http.MethodPost, "/engagements/default/scenarios", `{"name":"Foo"}`, "1")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errBody))
	assert.Equal(t, "name_exists", errBody.Error.Code)
}
