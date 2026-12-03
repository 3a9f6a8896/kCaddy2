package scenariostore_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newPaths returns a store Paths rooted in isolated scratch dirs. The handler and
// store tests keep engagement state out of the real home.
func newPaths(t *testing.T) scenariostore.Paths {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("KCADDY_ROOT", t.TempDir())
	base := t.TempDir()
	return scenariostore.Paths{
		Dir:        filepath.Join(base, "store"),
		ConfigPath: filepath.Join(base, "kcaddy.yaml"),
		JailBase:   base,
	}
}

func writeKcaddy(t *testing.T, p scenariostore.Paths, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(p.ConfigPath), 0o700))
	require.NoError(t, os.WriteFile(p.ConfigPath, []byte(content), 0o600))
}

func writeScenario(t *testing.T, p scenariostore.Paths, name, content string) {
	t.Helper()
	dir := filepath.Join(p.Dir, "scenarios")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(content), 0o600))
}

func readActive(t *testing.T, p scenariostore.Paths) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.Dir, "state.json"))
	require.NoError(t, err)
	var st struct {
		Active string `json:"active"`
	}
	require.NoError(t, json.Unmarshal(data, &st), "state.json must be valid JSON")
	return st.Active
}

func scenarioBytes(t *testing.T, p scenariostore.Paths, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.Dir, "scenarios", name+".yaml"))
	require.NoError(t, err)
	return data
}

const validConfig = "# base config\npaths:\n  root: \"%s\"\n"

func TestList_NoWriteOnFreshEngagement(t *testing.T) {
	p := newPaths(t)
	content := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, content)

	beforeInfo, err := os.Stat(p.ConfigPath)
	require.NoError(t, err)
	beforeSum := sha256.Sum256([]byte(content))

	st := scenariostore.New()
	page, err := st.List(context.Background(), p, "", 0)
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	row := page.Data[0]
	assert.Equal(t, "default", row.Name)
	assert.True(t, row.Virtual)
	assert.True(t, row.Active)
	require.NotNil(t, row.InSync)
	assert.True(t, *row.InSync)

	detail, err := st.Get(context.Background(), p, "default")
	require.NoError(t, err)
	assert.Equal(t, content, detail.Content)

	_, err = os.Stat(p.Dir)
	assert.True(t, os.IsNotExist(err), "no read may create the store dir")

	afterInfo, err := os.Stat(p.ConfigPath)
	require.NoError(t, err)
	afterData, err := os.ReadFile(p.ConfigPath)
	require.NoError(t, err)
	assert.Equal(t, beforeSum, sha256.Sum256(afterData), "kcaddy.yaml bytes unchanged")
	assert.Equal(t, beforeInfo.ModTime(), afterInfo.ModTime(), "kcaddy.yaml mtime unchanged")
}

func TestCreate_FirstMaterialisesDefault(t *testing.T) {
	p := newPaths(t)
	content := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, content)

	st := scenariostore.New()
	detail, err := st.Create(context.Background(), p, scenariostore.CreateInput{Name: "base"})
	require.NoError(t, err)
	assert.Equal(t, "base", detail.Name)
	assert.False(t, detail.Active, "a new scenario is not activated")

	assert.Equal(t, content, string(scenarioBytes(t, p, "default")), "default scenario equals kcaddy.yaml")
	assert.Equal(t, "default", readActive(t, p))
	assert.FileExists(t, filepath.Join(p.Dir, "scenarios", "base.yaml"))

	after, err := os.ReadFile(p.ConfigPath)
	require.NoError(t, err)
	assert.Equal(t, content, string(after), "kcaddy.yaml is never modified")
}

func TestCreate_RematerialisesWithoutOverwriting(t *testing.T) {
	p := newPaths(t)
	kcaddy := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, kcaddy)
	different := "# drifted\npaths:\n  root: \"" + p.JailBase + "\"\nforce_rebuild: true\n"
	writeScenario(t, p, "default", different) // no state.json

	st := scenariostore.New()
	_, err := st.Create(context.Background(), p, scenariostore.CreateInput{Name: "x"})
	require.NoError(t, err)

	assert.Equal(t, kcaddy, string(scenarioBytes(t, p, "default-2")), "default-2 is materialised from kcaddy.yaml")
	assert.Equal(t, "default-2", readActive(t, p))
	assert.Equal(t, different, string(scenarioBytes(t, p, "default")), "the existing default scenario is never overwritten")
}

func TestCreate_InvalidDocumentIsValidationError(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))

	bad := "bogus_root_key: 1\n"
	_, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "bad", Content: &bad})

	var ve *scenariostore.ValidationError
	require.ErrorAs(t, err, &ve)
	require.NotEmpty(t, ve.Issues)
	positioned := false
	for _, iss := range ve.Issues {
		if iss.Line > 0 && iss.Column > 0 {
			positioned = true
		}
	}
	assert.True(t, positioned, "at least one issue carries a line and column")

	_, statErr := os.Stat(filepath.Join(p.Dir, "scenarios", "bad.yaml"))
	assert.True(t, os.IsNotExist(statErr), "an invalid document creates no scenario file")
}

func TestCreate_Sources(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	src := "# seed\npaths:\n  root: \"" + p.JailBase + "\"\n"
	_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "base", Content: &src})
	require.NoError(t, err)

	t.Run("copy_of copies bytes verbatim", func(t *testing.T) {
		copyOf := "base"
		_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "clone", CopyOf: &copyOf})
		require.NoError(t, err)
		assert.Equal(t, scenarioBytes(t, p, "base"), scenarioBytes(t, p, "clone"))
	})

	t.Run("neither seeds a document that lints clean", func(t *testing.T) {
		detail, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "seeded"})
		require.NoError(t, err)
		assert.True(t, detail.Valid)
		assert.Zero(t, detail.ErrorCount)
		assert.Equal(t, 1, detail.ObjectCount, "the seed has a paths object")
	})

	t.Run("both content and copy_of is bad request", func(t *testing.T) {
		copyOf := "base"
		_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "bad", Content: &src, CopyOf: &copyOf})
		assert.ErrorIs(t, err, scenariostore.ErrBadRequest)
	})
}

func TestCreate_NameRules(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	for _, name := range []string{"../x", "a/b", ".hidden", "", strings.Repeat("a", 65)} {
		_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: name})
		assert.ErrorIs(t, err, scenariostore.ErrInvalidName, "name %q must be rejected", name)
	}

	_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "foo"})
	require.NoError(t, err)
	_, err = st.Create(ctx, p, scenariostore.CreateInput{Name: "Foo"})
	assert.ErrorIs(t, err, scenariostore.ErrNameExists, "uniqueness is case-insensitive")
}

func TestCreate_LimitReached(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	// The first create also materialises "default", so 199 user scenarios plus
	// default fill the cap of 200; the next create is the 201st scenario.
	for i := 0; i < 199; i++ {
		_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: fmt.Sprintf("s%d", i)})
		require.NoError(t, err, "scenario %d", i)
	}
	_, err := st.Create(ctx, p, scenariostore.CreateInput{Name: "overflow"})
	assert.ErrorIs(t, err, scenariostore.ErrLimitReached)
}

func TestList_SkipsNonScenarioEntries(t *testing.T) {
	p := newPaths(t)
	kcaddy := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, kcaddy)
	writeScenario(t, p, "ok", kcaddy)
	require.NoError(t, os.WriteFile(filepath.Join(p.Dir, "scenarios", "bad name.yaml"), []byte("x"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(p.Dir, "scenarios", "x.yaml"), 0o700))

	page, err := scenariostore.New().List(context.Background(), p, "", 0)
	require.NoError(t, err)
	assert.Equal(t, 2, page.Skipped)
	for _, row := range page.Data {
		assert.NotContains(t, []string{"bad name", "x"}, row.Name)
	}
}

func TestList_Pagination(t *testing.T) {
	p := newPaths(t)
	kcaddy := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, kcaddy)
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		writeScenario(t, p, n, "# "+n+"\npaths:\n  root: \""+p.JailBase+"\"\n")
	}
	// A valid, present active keeps the list to exactly five real rows.
	require.NoError(t, os.WriteFile(filepath.Join(p.Dir, "state.json"), []byte(`{"active":"a"}`), 0o600))

	st := scenariostore.New()
	var got []string
	cursor := ""
	pages := 0
	for {
		page, err := st.List(context.Background(), p, cursor, 2)
		require.NoError(t, err)
		pages++
		for _, row := range page.Data {
			got = append(got, row.Name)
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
		require.LessOrEqual(t, pages, 3, "must not loop past three pages")
	}
	assert.Equal(t, 3, pages)
	assert.Equal(t, []string{"a", "b", "c", "d", "e"}, got)
}

func TestList_StateActiveTraversalIgnored(t *testing.T) {
	p := newPaths(t)
	kcaddy := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, kcaddy)
	writeScenario(t, p, "s1", kcaddy) // bytes equal kcaddy → resolves active to s1
	require.NoError(t, os.WriteFile(filepath.Join(p.Dir, "state.json"),
		[]byte(`{"active":"../../etc/passwd"}`), 0o600))

	page, err := scenariostore.New().List(context.Background(), p, "", 0)
	require.NoError(t, err)
	var active string
	for _, row := range page.Data {
		assert.NotContains(t, row.Name, "passwd")
		assert.NotContains(t, row.Name, "..")
		if row.Active {
			active = row.Name
		}
	}
	assert.Equal(t, "s1", active, "a traversal active value is ignored; the matching scenario is active")
}

func TestCreate_ImportSanitisesAndWarns(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))

	// BOM, a zero-width space in a comment, and CRLF line endings.
	content := bomStr + "# note" + zwspStr + "\npaths:\r\n  root: \"" + p.JailBase + "\"\r\n"
	detail, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "imp", Content: &content})
	require.NoError(t, err)

	stored := string(scenarioBytes(t, p, "imp"))
	assert.NotContains(t, stored, bomStr)
	assert.NotContains(t, stored, zwspStr)
	assert.NotContains(t, stored, "\r")

	warned := false
	for _, iss := range detail.Issues {
		if iss.Code == "doc.control_chars" {
			warned = true
		}
	}
	assert.True(t, warned, "the detail carries a doc.control_chars warning")
}

func TestCreate_ConcurrentDistinctNames(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()

	const n = 20
	errs := make([]error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = st.Create(context.Background(), p, scenariostore.CreateInput{Name: fmt.Sprintf("c%d", i)})
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		assert.NoError(t, err, "create %d", i)
	}
	// state.json stays valid JSON.
	assert.Equal(t, "default", readActive(t, p))
}
