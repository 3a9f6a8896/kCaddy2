package scenariostore_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func shaOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type pendingInfo struct {
	Op   string `json:"op"`
	From string `json:"from"`
	To   string `json:"to"`
}

func readPending(t *testing.T, p scenariostore.Paths) *pendingInfo {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.Dir, "state.json"))
	require.NoError(t, err)
	var st struct {
		Pending *pendingInfo `json:"pending"`
	}
	require.NoError(t, json.Unmarshal(data, &st))
	return st.Pending
}

func writeStateJSON(t *testing.T, p scenariostore.Paths, raw string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(p.Dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(p.Dir, "state.json"), []byte(raw), 0o600))
}

func trashEntries(t *testing.T, p scenariostore.Paths) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(p.Dir, ".trash"))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func headersContent(base string, names ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# headers config\npaths:\n  root: %q\nhelpers:\n  headers:\n", base)
	for _, n := range names {
		fmt.Fprintf(&b, "    %s:\n      set:\n        - \"Server: nginx\"\n", n)
	}
	return b.String()
}

// dupKeyContent parses cleanly but carries a duplicate map key: an error on save,
// a warning on activate/adopt.
const dupKeyContent = "Caddyfile:\n  import_folders:\n    - sites-enabled\n  encode: gzip\n  encode: zstd\n"

// activeStore materialises the default scenario from kcaddy.yaml and returns the
// store, the default content, and the default scenario's sha token.
func activeStore(t *testing.T) (*scenariostore.Store, scenariostore.Paths, string, string) {
	t.Helper()
	p := newPaths(t)
	content := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, content)
	st := scenariostore.New()
	// A no-op create materialises default and marks it active.
	_, err := st.Create(context.Background(), p, scenariostore.CreateInput{Name: "seed"})
	require.NoError(t, err)
	require.Equal(t, "default", readActive(t, p))
	return st, p, content, shaOf([]byte(content))
}

func TestSave_InactiveWritesOneFileKcaddyUnchanged(t *testing.T) {
	st, p, content, _ := activeStore(t)
	// "seed" is inactive; save it with new valid content.
	seed := scenarioBytes(t, p, "seed")
	newBody := "# edited seed\npaths:\n  root: \"" + p.JailBase + "\"\nforce_rebuild: true\n"

	res, err := st.Save(context.Background(), p, "seed", newBody, shaOf(seed))
	require.NoError(t, err)
	assert.False(t, res.Detail.Active)
	assert.Empty(t, res.Removed)
	assert.Empty(t, res.Backup)

	assert.Equal(t, newBody, string(scenarioBytes(t, p, "seed")))
	kdata, err := os.ReadFile(p.ConfigPath)
	require.NoError(t, err)
	assert.Equal(t, content, string(kdata), "kcaddy.yaml byte-identical after inactive save")
}

func TestSave_ActiveWritesBothFilesInSync(t *testing.T) {
	st, p, content, token := activeStore(t)
	newBody := content + "force_rebuild: true\n"

	res, err := st.Save(context.Background(), p, "default", newBody, token)
	require.NoError(t, err)
	assert.True(t, res.Detail.Active)
	require.NotNil(t, res.Detail.InSync)
	assert.True(t, *res.Detail.InSync)

	scen := scenarioBytes(t, p, "default")
	kdata, err := os.ReadFile(p.ConfigPath)
	require.NoError(t, err)
	assert.Equal(t, newBody, string(scen))
	assert.Equal(t, scen, kdata, "scenario and kcaddy.yaml are byte-equal after active save")
}

func TestSave_StaleTokenWritesNothing(t *testing.T) {
	st, p, content, _ := activeStore(t)
	before := scenarioBytes(t, p, "default")

	_, err := st.Save(context.Background(), p, "default", content+"force_rebuild: true\n", "deadbeef")
	assert.ErrorIs(t, err, scenariostore.ErrConflict)
	assert.Equal(t, before, scenarioBytes(t, p, "default"), "scenario unchanged on conflict")
	kdata, _ := os.ReadFile(p.ConfigPath)
	assert.Equal(t, content, string(kdata), "kcaddy.yaml unchanged on conflict")
}

func TestSave_InvalidAndDuplicateKeyAreValidationErrors(t *testing.T) {
	st, p, _, token := activeStore(t)

	_, err := st.Save(context.Background(), p, "default", "bogus_root_key: 1\n", token)
	var ve *scenariostore.ValidationError
	require.ErrorAs(t, err, &ve)

	_, err = st.Save(context.Background(), p, "default", dupKeyContent, token)
	require.ErrorAs(t, err, &ve, "yaml.duplicate_key is an error on save")
	dup := false
	for _, iss := range ve.Issues {
		if iss.Code == "yaml.duplicate_key" {
			dup = true
		}
	}
	assert.True(t, dup)
}

func TestSave_DropsObjectTrashesPrevious(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	both := headersContent(p.JailBase, "profa", "profb")
	created, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "s", Content: &both})
	require.NoError(t, err)

	// Drop profb.
	one := headersContent(p.JailBase, "profa")
	res, err := st.Save(ctx, p, "s", one, created.SHA256)
	require.NoError(t, err)
	require.Len(t, res.Removed, 1)
	assert.Equal(t, scenariostore.ObjectRef{Section: "headers", Name: "profb"}, res.Removed[0])
	require.NotEmpty(t, res.Backup)

	backup, err := os.ReadFile(filepath.Join(p.Dir, res.Backup))
	require.NoError(t, err)
	assert.Equal(t, created.Content, string(backup), "backup holds the previous content")
}

func TestSave_NoDropCreatesNoTrash(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	both := headersContent(p.JailBase, "profa", "profb")
	created, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "s", Content: &both})
	require.NoError(t, err)

	res, err := st.Save(ctx, p, "s", both, created.SHA256)
	require.NoError(t, err)
	assert.Empty(t, res.Removed)
	assert.Empty(t, res.Backup)
	assert.Empty(t, trashEntries(t, p), "a save that drops nothing creates no trash file")
}

func TestSave_FaultInjectionLeavesPendingThenRecovers(t *testing.T) {
	st, p, content, token := activeStore(t)
	newBody := content + "force_rebuild: true\n"

	restore := scenariostore.SetActiveCopyFailpointForTest(p.ConfigPath, func() error {
		return errors.New("induced active-copy failure")
	})
	_, err := st.Save(context.Background(), p, "default", newBody, token)
	var ace *scenariostore.ActiveCopyError
	require.ErrorAs(t, err, &ace)
	assert.True(t, ace.ScenarioSaved)

	assert.Equal(t, newBody, string(scenarioBytes(t, p, "default")), "scenario file written")
	kdata, _ := os.ReadFile(p.ConfigPath)
	assert.Equal(t, content, string(kdata), "kcaddy.yaml left stale after failed copy")

	pend := readPending(t, p)
	require.NotNil(t, pend)
	assert.Equal(t, "save-active", pend.Op)
	assert.Equal(t, "default", pend.To)

	restore()
	// The next mutation first completes the copy and clears the record.
	_, err = st.Create(context.Background(), p, scenariostore.CreateInput{Name: "trig"})
	require.NoError(t, err)
	kdata2, _ := os.ReadFile(p.ConfigPath)
	assert.Equal(t, newBody, string(kdata2), "recovery completed the active copy")
	assert.Equal(t, scenarioBytes(t, p, "default"), kdata2)
	assert.Nil(t, readPending(t, p), "pending cleared after recovery")
}

func TestRecovery_Activate(t *testing.T) {
	p := newPaths(t)
	a := fmt.Sprintf(validConfig, p.JailBase)
	b := a + "force_rebuild: true\n"
	writeKcaddy(t, p, a)
	writeScenario(t, p, "default", a)
	writeScenario(t, p, "target", b)
	writeStateJSON(t, p, `{"active":"default","pending":{"op":"activate","from":"default","to":"target"}}`)

	_, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "trig"})
	require.NoError(t, err)

	kdata, _ := os.ReadFile(p.ConfigPath)
	assert.Equal(t, b, string(kdata), "kcaddy.yaml holds the target after activate recovery")
	assert.Equal(t, "target", readActive(t, p))
	assert.Nil(t, readPending(t, p))
}

func TestRecovery_ActivateTargetMissingFallsBack(t *testing.T) {
	p := newPaths(t)
	a := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, a)
	writeScenario(t, p, "default", a)
	writeStateJSON(t, p, `{"active":"default","pending":{"op":"activate","from":"default","to":"gone"}}`)

	_, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "trig"})
	require.NoError(t, err)

	kdata, _ := os.ReadFile(p.ConfigPath)
	assert.Equal(t, a, string(kdata), "kcaddy.yaml unchanged when the target is gone")
	assert.Equal(t, "default", readActive(t, p), "active falls back to from")
	assert.Nil(t, readPending(t, p))
}

func TestRecovery_Adopt(t *testing.T) {
	p := newPaths(t)
	a := fmt.Sprintf(validConfig, p.JailBase)
	b := a + "force_rebuild: true\n"
	writeKcaddy(t, p, b) // out-of-band bytes
	writeScenario(t, p, "default", a)
	writeStateJSON(t, p, `{"active":"default","pending":{"op":"adopt","to":"default"}}`)

	_, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "trig"})
	require.NoError(t, err)

	assert.Equal(t, b, string(scenarioBytes(t, p, "default")), "scenario adopts kcaddy.yaml bytes")
	assert.Nil(t, readPending(t, p))
}

func TestRecovery_RenameActive(t *testing.T) {
	p := newPaths(t)
	a := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, a)
	writeScenario(t, p, "renamed", a) // the "to" file exists; "from" is gone
	writeStateJSON(t, p, `{"active":"old","pending":{"op":"rename-active","from":"old","to":"renamed"}}`)

	_, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "trig"})
	require.NoError(t, err)

	assert.Equal(t, "renamed", readActive(t, p), "active points at the file that exists (to wins)")
	assert.Nil(t, readPending(t, p))
}

func TestRename_UpdatesActiveAndRejectsConflicts(t *testing.T) {
	st, p, _, token := activeStore(t)
	ctx := context.Background()

	// Stale token writes nothing.
	_, err := st.Rename(ctx, p, "default", "renamed", "stale")
	assert.ErrorIs(t, err, scenariostore.ErrConflict)
	assert.Equal(t, "default", readActive(t, p))

	// Duplicate target name.
	_, err = st.Rename(ctx, p, "default", "seed", token)
	assert.ErrorIs(t, err, scenariostore.ErrNameExists)

	// Happy path on the active scenario keeps the active pointer correct.
	detail, err := st.Rename(ctx, p, "default", "primary", token)
	require.NoError(t, err)
	assert.Equal(t, "primary", detail.Name)
	assert.True(t, detail.Active)
	assert.Equal(t, "primary", readActive(t, p))
	assert.NoFileExists(t, filepath.Join(p.Dir, "scenarios", "default.yaml"))
	assert.FileExists(t, filepath.Join(p.Dir, "scenarios", "primary.yaml"))
}

func TestRename_ActiveDriftRefused(t *testing.T) {
	st, p, content, token := activeStore(t)
	// Out-of-band edit of kcaddy.yaml.
	require.NoError(t, os.WriteFile(p.ConfigPath, []byte(content+"force_rebuild: true\n"), 0o600))

	_, err := st.Rename(context.Background(), p, "default", "renamed", token)
	assert.ErrorIs(t, err, scenariostore.ErrActiveDrift)
	assert.Equal(t, "default", readActive(t, p))
}

func TestDelete_ActiveRefusedOtherTrashed(t *testing.T) {
	st, p, _, token := activeStore(t)
	ctx := context.Background()

	_, err := st.Delete(ctx, p, "default", token)
	assert.ErrorIs(t, err, scenariostore.ErrScenarioActive)

	seed := scenarioBytes(t, p, "seed")
	trashed, err := st.Delete(ctx, p, "seed", shaOf(seed))
	require.NoError(t, err)
	require.NotEmpty(t, trashed)
	assert.NoFileExists(t, filepath.Join(p.Dir, "scenarios", "seed.yaml"))
	moved, err := os.ReadFile(filepath.Join(p.Dir, trashed))
	require.NoError(t, err)
	assert.Equal(t, seed, moved, "trashed file holds identical bytes")

	// The deleted scenario no longer appears in the listing.
	page, err := st.List(ctx, p, "", 0)
	require.NoError(t, err)
	for _, row := range page.Data {
		assert.NotEqual(t, "seed", row.Name)
	}
}

func TestDelete_StaleTokenKeepsFile(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()
	_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "keep"})
	require.NoError(t, err)

	_, err = st.Delete(ctx, p, "keep", "stale")
	assert.ErrorIs(t, err, scenariostore.ErrConflict)
	assert.FileExists(t, filepath.Join(p.Dir, "scenarios", "keep.yaml"))
}

func TestActivate_DuplicateKeySucceedsWithWarning(t *testing.T) {
	st, p, content, _ := activeStore(t)
	// A scenario imported out of band with a duplicate key.
	writeScenario(t, p, "dup", dupKeyContent)

	res, err := st.Activate(context.Background(), p, "dup", strPtr(shaOf([]byte(content))))
	require.NoError(t, err)
	assert.Equal(t, "dup", res.Active)
	warned := false
	for _, iss := range res.Issues {
		if iss.Code == "yaml.duplicate_key" {
			warned = true
			assert.Equal(t, "warning", string(iss.Severity))
		}
	}
	assert.True(t, warned, "the duplicate key is returned as a warning")
	kdata, _ := os.ReadFile(p.ConfigPath)
	assert.Equal(t, dupKeyContent, string(kdata))
	assert.Equal(t, "dup", readActive(t, p))
}

func TestActivate_StaleActiveTokenRefused(t *testing.T) {
	st, p, _, _ := activeStore(t)
	writeScenario(t, p, "other", fmt.Sprintf(validConfig, p.JailBase)+"force_rebuild: true\n")

	_, err := st.Activate(context.Background(), p, "other", strPtr("stale"))
	assert.ErrorIs(t, err, scenariostore.ErrConflict)
	assert.Equal(t, "default", readActive(t, p))
}

func TestActivate_DriftBacksUpKcaddy(t *testing.T) {
	st, p, content, _ := activeStore(t)
	// Drift kcaddy.yaml out of band; the active scenario (default) still holds content.
	drifted := content + "force_rebuild: true\n"
	require.NoError(t, os.WriteFile(p.ConfigPath, []byte(drifted), 0o600))
	writeScenario(t, p, "target", content+"force_rebuild: false\n")

	res, err := st.Activate(context.Background(), p, "target", strPtr(shaOf([]byte(drifted))))
	require.NoError(t, err)
	require.NotEmpty(t, res.Backup)
	assert.Contains(t, res.Backup, "-kcaddy-")
	backup, err := os.ReadFile(filepath.Join(p.Dir, res.Backup))
	require.NoError(t, err)
	assert.Equal(t, drifted, string(backup), "backup holds the drifted kcaddy.yaml bytes")
}

func TestAdopt_InSyncIsNoOp(t *testing.T) {
	st, p, content, _ := activeStore(t)
	res, err := st.Adopt(context.Background(), p, shaOf([]byte(content)))
	require.NoError(t, err)
	assert.Empty(t, res.Backup)
	assert.Empty(t, trashEntries(t, p), "an in-sync adopt writes nothing")
}

func TestAdopt_DriftCopiesKcaddyIntoScenario(t *testing.T) {
	st, p, content, _ := activeStore(t)
	drifted := content + "force_rebuild: true\n"
	require.NoError(t, os.WriteFile(p.ConfigPath, []byte(drifted), 0o600))

	res, err := st.Adopt(context.Background(), p, shaOf([]byte(drifted)))
	require.NoError(t, err)
	require.NotEmpty(t, res.Backup)
	backup, err := os.ReadFile(filepath.Join(p.Dir, res.Backup))
	require.NoError(t, err)
	assert.Equal(t, content, string(backup), "backup holds the scenario's previous bytes")

	assert.Equal(t, drifted, string(scenarioBytes(t, p, "default")), "scenario now equals kcaddy.yaml")
}

func TestUpdate_InvalidEditNoWriteValidEditBothFiles(t *testing.T) {
	st, p, content, token := activeStore(t)
	ctx := context.Background()
	before := scenarioBytes(t, p, "default")

	_, err := st.Update(ctx, p, "default", token, func(_ []byte) ([]byte, error) {
		return []byte("bogus_root_key: 1\n"), nil
	})
	var ve *scenariostore.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, before, scenarioBytes(t, p, "default"), "invalid edit writes nothing")

	next := []byte(content + "force_rebuild: true\n")
	detail, err := st.Update(ctx, p, "default", token, func(_ []byte) ([]byte, error) {
		return next, nil
	})
	require.NoError(t, err)
	assert.True(t, detail.Active)
	assert.Equal(t, next, scenarioBytes(t, p, "default"))
	kdata, _ := os.ReadFile(p.ConfigPath)
	assert.Equal(t, next, kdata, "a valid edit on the active scenario updates both files")
}

func TestActivate_ConcurrentWithLegacyWriteConfigNoDeadlock(t *testing.T) {
	p := newPaths(t)
	scen := "# scenario\nforce_rebuild: true\n"
	writeKcaddy(t, p, scen)
	st := scenariostore.New()
	ctx := context.Background()
	_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "seed"})
	require.NoError(t, err)
	require.Equal(t, "default", readActive(t, p))

	svc, err := mgmt.NewWithConfigPath(t.TempDir(), p.ConfigPath, nil)
	require.NoError(t, err)

	writeA := "force_rebuild: false\n"
	writeB := "force_rebuild: true\n"
	known := map[string]bool{scen: true, writeA: true, writeB: true}

	const iters = 80
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			cur, _ := os.ReadFile(p.ConfigPath)
			tok := shaOf(cur)
			body := writeA
			if i%2 == 0 {
				body = writeB
			}
			_, _ = svc.WriteConfig(context.Background(), body, &tok) // conflicts ignored
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			cur, _ := os.ReadFile(p.ConfigPath)
			tok := shaOf(cur)
			_, _ = st.Activate(context.Background(), p, "default", &tok) // conflicts ignored
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < iters*2; i++ {
			cur, err := os.ReadFile(p.ConfigPath)
			if err == nil {
				assert.True(t, known[string(cur)], "kcaddy.yaml always holds one complete content")
			}
		}
	}()

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock: concurrent WriteConfig and Activate did not finish in 5s")
	}

	final, _ := os.ReadFile(p.ConfigPath)
	assert.True(t, known[string(final)], "final kcaddy.yaml is a complete content")
}

func strPtr(s string) *string { return &s }
