package scenariostore_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// --- template test helpers ---

func templateDir(p scenariostore.Paths, section string) string {
	return filepath.Join(p.Dir, "templates", section)
}

func templateFile(p scenariostore.Paths, section, name string) string {
	return filepath.Join(templateDir(p, section), name+".yaml")
}

func writeTemplateFile(t *testing.T, p scenariostore.Paths, section, name, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(templateDir(p, section), 0o700))
	require.NoError(t, os.WriteFile(templateFile(p, section, name), []byte(content), 0o600))
}

func templateExists(p scenariostore.Paths, section, name string) bool {
	info, err := os.Stat(templateFile(p, section, name))
	return err == nil && info.Mode().IsRegular()
}

func headersValues() any {
	return map[string]any{"set": []any{"Server: nginx"}}
}

func decodeYAML(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, yaml.Unmarshal(data, &m))
	return m
}

func TestTemplates_CreateGetListDeleteHeaders(t *testing.T) {
	p := newPaths(t)
	content := fmt.Sprintf(validConfig, p.JailBase)
	writeKcaddy(t, p, content)
	st := scenariostore.New()
	ctx := context.Background()

	note := "the note"
	d, err := st.CreateTemplate(ctx, p, "headers", scenariostore.TemplateInput{Name: "tpl", Note: &note, Values: headersValues()})
	require.NoError(t, err)
	assert.Equal(t, "tpl", d.Name)
	assert.True(t, d.Valid)
	assert.Equal(t, "the note", d.Note)

	// The file holds the bare mapping (not a wrapped document).
	raw, err := os.ReadFile(templateFile(p, "headers", "tpl"))
	require.NoError(t, err)
	assert.Contains(t, string(raw), "set:")
	assert.NotContains(t, string(raw), "helpers:")
	assert.NotContains(t, string(raw), "headers:")

	got, err := st.GetTemplate(ctx, p, "headers", "tpl")
	require.NoError(t, err)
	assert.Equal(t, d.SHA256, got.SHA256)

	page, err := st.ListTemplates(ctx, p, "headers", "", 0)
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	assert.Equal(t, "tpl", page.Data[0].Name)

	// Delete moves the file to trash with identical bytes.
	trashed, err := st.DeleteTemplate(ctx, p, "headers", "tpl", d.SHA256)
	require.NoError(t, err)
	assert.Contains(t, trashed, "-template-")
	assert.False(t, templateExists(p, "headers", "tpl"))
	moved, err := os.ReadFile(filepath.Join(p.Dir, trashed))
	require.NoError(t, err)
	assert.Equal(t, raw, moved, "trash holds the identical template bytes")
}

func TestTemplates_ListFreshIsEmptyNoStoreDir(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))

	page, err := scenariostore.New().ListTemplates(context.Background(), p, "", "", 0)
	require.NoError(t, err)
	assert.Empty(t, page.Data)

	_, statErr := os.Stat(p.Dir)
	assert.True(t, os.IsNotExist(statErr), "a template list must not create the store dir")
}

func TestTemplates_SitesSitenameFollowsName(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	d, err := st.CreateTemplate(ctx, p, "sites", scenariostore.TemplateInput{
		Name: "shop", Values: map[string]any{"domains": "a.example"},
	})
	require.NoError(t, err)
	raw, err := os.ReadFile(templateFile(p, "sites", "shop"))
	require.NoError(t, err)
	assert.Contains(t, string(raw), "sitename: shop")

	// Rename to "store": the file is renamed and the sitename follows.
	d2, err := st.UpdateTemplate(ctx, p, "sites", "shop", scenariostore.TemplateInput{
		Name: "store", Values: map[string]any{"domains": "a.example"}, IfMatchSHA256: d.SHA256,
	})
	require.NoError(t, err)
	assert.Equal(t, "store", d2.Name)
	assert.False(t, templateExists(p, "sites", "shop"), "old file is gone")
	assert.True(t, templateExists(p, "sites", "store"))
	raw2, err := os.ReadFile(templateFile(p, "sites", "store"))
	require.NoError(t, err)
	assert.Contains(t, string(raw2), "sitename: store")
}

func TestTemplates_CreateExistsIsTemplateExists(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	_, err := st.CreateTemplate(ctx, p, "headers", scenariostore.TemplateInput{Name: "tpl", Values: headersValues()})
	require.NoError(t, err)
	_, err = st.CreateTemplate(ctx, p, "headers", scenariostore.TemplateInput{Name: "tpl", Values: headersValues()})
	assert.ErrorIs(t, err, scenariostore.ErrTemplateExists)
}

func TestTemplates_NonTemplatableSectionIsInvalid(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	_, err := st.CreateTemplate(ctx, p, "document", scenariostore.TemplateInput{Name: "x", Values: map[string]any{}})
	assert.ErrorIs(t, err, scenariostore.ErrInvalidSection)
	_, err = st.ListTemplates(ctx, p, "nope", "", 0)
	assert.ErrorIs(t, err, scenariostore.ErrInvalidSection)
}

func TestDisableEnable_RoundTripDecodeEqual(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))
	st := scenariostore.New()
	ctx := context.Background()

	original := headersContent(p.JailBase, "h1")
	writeScenario(t, p, "s", original)

	dis, err := st.DisableComponent(ctx, p, "s", "headers", scenariostore.ComponentID("headers", "h1"), shaOf([]byte(original)), nil)
	require.NoError(t, err)
	assert.NotContains(t, string(scenarioBytes(t, p, "s")), "h1", "the object leaves the scenario")
	require.True(t, templateExists(p, "headers", "h1"))

	en, err := st.EnableTemplate(ctx, p, "headers", "h1", "s", dis.ScenarioSHA256, nil)
	require.NoError(t, err)
	assert.Equal(t, "h1", en.Component.Name)
	assert.False(t, templateExists(p, "headers", "h1"), "the template is consumed")

	assert.Equal(t, decodeYAML(t, []byte(original)), decodeYAML(t, scenarioBytes(t, p, "s")),
		"disable then enable returns a decode-equal document")
}

func TestRecover_DisablePendingRollsBackTemplate(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))

	// The scenario still holds h1 (the scenario write never happened) and the
	// half-written template exists: recovery rolls the template back to trash.
	writeScenario(t, p, "s", headersContent(p.JailBase, "h1"))
	writeTemplateFile(t, p, "headers", "h1", "set:\n  - \"Server: nginx\"\n")
	writeStateJSON(t, p, `{"active":"","pending":{"op":"disable","from":"s/headers/h1","to":"h1"}}`)

	// Any mutation triggers recovery first.
	_, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "trigger"})
	require.NoError(t, err)

	assert.False(t, templateExists(p, "headers", "h1"), "the rolled-back template is gone")
	assert.Nil(t, readPending(t, p), "the pending record is cleared")
	var found bool
	for _, n := range trashEntries(t, p) {
		if strings.Contains(n, "-template-") {
			found = true
		}
	}
	assert.True(t, found, "the template was moved to trash")
}

func TestRecover_EnablePendingCompletesTrash(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, fmt.Sprintf(validConfig, p.JailBase))

	// The scenario holds h1 (the scenario write happened) and the template still
	// exists (the trash move did not): recovery completes it by trashing it.
	writeScenario(t, p, "s", headersContent(p.JailBase, "h1"))
	writeTemplateFile(t, p, "headers", "h1", "set:\n  - \"Server: nginx\"\n")
	writeStateJSON(t, p, `{"active":"","pending":{"op":"enable","from":"headers/h1","to":"s/h1"}}`)

	_, err := scenariostore.New().Create(context.Background(), p, scenariostore.CreateInput{Name: "trigger"})
	require.NoError(t, err)

	assert.False(t, templateExists(p, "headers", "h1"), "the completed template is trashed")
	assert.Nil(t, readPending(t, p))
}
