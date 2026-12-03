package mgmtscenario_test

import (
	"encoding/json"
	"strings"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtscenario"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateSection_HeaderMergeKeepsOmittedProfile(t *testing.T) {
	t.Parallel()
	raw := []byte(`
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
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
		Path:    "/tmp/kcaddy.yaml",
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.ResponseHeaders, map[string]any{
		"h1": map[string]any{"set": []any{"X-One: a"}},
	})
	require.NoError(t, err)
	require.NotNil(t, got.Clone)
	_, hasH1 := got.Clone.Headers["h1"]
	_, hasH2 := got.Clone.Headers["h2"]
	assert.True(t, hasH1, "overlay must keep updated h1")
	assert.True(t, hasH2, "omitted live profile h2 must survive merge-by-key")
	assert.False(t, got.HasError(), "clean response_headers must not 422 solely because live sites[] is dirty")
	for _, iss := range got.Issues {
		assert.NotEqual(t, "sites.domains", iss.Code)
		if iss.Path != nil {
			assert.False(t, strings.HasPrefix(*iss.Path, "sites"), "other-section live dirt must be filtered: %s", *iss.Path)
		}
	}
}

func TestValidateSection_GlobalSettingsOmitsCorazaKeepsCRS(t *testing.T) {
	t.Parallel()
	doc, _ := fixtureDoc(t)
	svc := mgmtscenario.New(stubConfig{doc: doc})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.GlobalSettings, map[string]any{
		"paths": map[string]any{"www": "www"},
	})
	require.NoError(t, err)
	require.NotNil(t, got.Clone)
	require.NotNil(t, got.Clone.Coraza)
	assert.True(t, got.Clone.Coraza.CRSEnabled, "omitted coraza must keep live crs_enabled (not Decode defaults)")
}

func TestValidateSection_OutOfScopeKeysSkipped(t *testing.T) {
	t.Parallel()
	doc, _ := fixtureDoc(t)
	svc := mgmtscenario.New(stubConfig{doc: doc})
	before, err := svc.ValidateSection(t.Context(), liveID(), api.Filters, map[string]any{})
	require.NoError(t, err)
	require.NotNil(t, before.Clone)

	got, err := svc.ValidateSection(t.Context(), liveID(), api.Filters, map[string]any{
		"sites": map[string]any{"evil": map[string]any{"sitename": "evil"}},
		"Caddyfile": map[string]any{
			"import_folders": []any{"pwned"},
		},
		"block_bots": map[string]any{
			"type": "blacklist",
			"kind": "ua",
			"list": []any{"curl"},
		},
	})
	require.NoError(t, err)
	require.True(t, hasCode(got.Issues, "scope.out_of_scope"))
	require.NotNil(t, got.Clone)
	assert.Equal(t, before.Clone.Sites, got.Clone.Sites, "out-of-scope sites must not be applied")
	require.NotNil(t, got.Clone.Caddyfile)
	require.NotNil(t, before.Clone.Caddyfile)
	assert.Equal(t, before.Clone.Caddyfile.ImportFolders, got.Clone.Caddyfile.ImportFolders)
	_, stillFilter := got.Clone.Filters["block_bots"]
	assert.True(t, stillFilter)
}

func TestValidateSection_UndecodableDiskNoEmptyOverlay(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: ": not yaml",
		Path:    "/tmp/kcaddy.yaml",
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.ResponseHeaders, map[string]any{
		"alpha": map[string]any{"set": []any{"Server: nginx"}},
	})
	require.NoError(t, err)
	assert.True(t, got.HasError())
	assert.True(t, hasCode(got.Issues, "yaml.parse") || hasCode(got.Issues, "yaml.root_kind"))
	assert.Nil(t, got.Clone, "must not overlay onto an empty Document when disk YAML is undecodable")
}

func TestValidateSection_MergeKeyNotYAMLMerge(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers:
    h1:
      set:
        - "X-One: a"
    h2:
      set:
        - "X-Two: b"
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.ResponseHeaders, map[string]any{
		"<<": map[string]any{"set": []any{"X-Merged: yes"}},
	})
	require.NoError(t, err)
	require.NotNil(t, got.Clone)
	assert.Equal(t, []string{"X-One: a"}, got.Clone.Headers["h1"].Set)
	assert.Equal(t, []string{"X-Two: b"}, got.Clone.Headers["h2"].Set)
	assert.NotContains(t, got.Clone.Headers, "<<")
	assert.True(t, hasCode(got.Issues, "unknown_key") || hasCode(got.Issues, "scope.out_of_scope"),
		"payload << must not be a YAML merge key")
}

func TestValidateSection_HTTPIssueDTOOmitsReceivedExample(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers:
    h1:
      set:
        - "X-One: a"
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.ResponseHeaders, map[string]any{
		"h1": map[string]any{"set": []any{"not-a-kv"}},
	})
	require.NoError(t, err)
	require.NotEmpty(t, got.Issues)
	b, err := json.Marshal(got.Issues)
	require.NoError(t, err)
	text := strings.ToLower(string(b))
	assert.NotContains(t, text, `"received"`)
	assert.NotContains(t, text, `"example"`)
	assert.NotContains(t, text, `"received_kind"`)
	assert.NotContains(t, text, `"receivedkind"`)
}

func TestValidateSection_UnknownScenario(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false)}})
	_, err := svc.ValidateSection(t.Context(), uuid.MustParse("11111111-1111-1111-1111-111111111111"), api.Filters, map[string]any{})
	require.ErrorIs(t, err, mgmtscenario.ErrNotFound)
}

func TestValidateSection_InvalidSection(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false)}})
	_, err := svc.ValidateSection(t.Context(), liveID(), api.MgmtComponentSection("not_a_section"), map[string]any{})
	require.ErrorIs(t, err, mgmtscenario.ErrInvalidSection)
}

func TestValidateSection_MissingFileNotNotFound(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false), Content: ""}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.ResponseHeaders, map[string]any{
		"alpha": map[string]any{"set": []any{"Server: nginx"}},
	})
	require.NoError(t, err)
	assert.NotNil(t, got.Clone)
	_, hasAlpha := got.Clone.Headers["alpha"]
	assert.True(t, hasAlpha)
}

func TestValidateSection_Oversize(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false)}})
	huge := strings.Repeat("a", (1<<20)+1)
	_, err := svc.ValidateSection(t.Context(), liveID(), api.ResponseHeaders, map[string]any{
		"p": map[string]any{"set": []any{huge}},
	})
	require.ErrorIs(t, err, mgmtscenario.ErrOversize)
}

func hasCode(issues []api.MgmtIssue, code string) bool {
	for _, iss := range issues {
		if iss.Code == code {
			return true
		}
	}
	return false
}
