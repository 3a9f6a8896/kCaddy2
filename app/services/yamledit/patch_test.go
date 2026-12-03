package yamledit

import (
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const commentsSrc = `helpers:
  reverse_proxy:
    # sibling profile comment
    sib:
      matcher: '*'
      uri: http://sib:8080
    # edited profile head comment
    edited:
      matcher: '*' # inline on untouched key
      uri: http://old:8080
`

func TestPatch_preservesComments(t *testing.T) {
	root := mustParse(t, commentsSrc)
	res, err := Patch(root, Locator{Section: "reverse_proxy", Name: "edited"},
		map[string]any{"matcher": "*", "uri": "http://new:8080"}, nil)
	require.NoError(t, err)
	assert.Empty(t, res.StyleChanged)

	out, err := Emit(root)
	require.NoError(t, err)
	text := string(out)

	assert.Contains(t, text, "sibling profile comment")
	assert.Contains(t, text, "edited profile head comment")
	assert.Contains(t, text, "inline on untouched key")

	// matcher stays before uri in the edited profile.
	assert.Less(t, strings.Index(text, "inline on untouched key"),
		strings.Index(text, "http://new:8080"))

	doc, _ := caddyconfig.Decode(out)
	assert.Equal(t, "http://new:8080", doc.ReverseProxies["edited"].URI)
	assert.Equal(t, "http://sib:8080", doc.ReverseProxies["sib"].URI)

	goldenCompare(t, "comments.golden.yaml", out)
}

const addRemoveSrc = `helpers:
  reverse_proxy:
    prof:
      matcher: '*' # inline keep
      uri: http://x:8080
      # comment on custom_config
      custom_config: foo
`

func TestPatch_addCatalogueOrderRemoveComment(t *testing.T) {
	root := mustParse(t, addRemoveSrc)
	// Drop custom_config (absent); add header_up and header_down (new keys).
	_, err := Patch(root, Locator{Section: "reverse_proxy", Name: "prof"}, map[string]any{
		"matcher":     "*",
		"uri":         "http://x:8080",
		"header_down": map[string]any{"set": []any{"C: d"}},
		"header_up":   map[string]any{"set": []any{"A: b"}},
	}, nil)
	require.NoError(t, err)

	out, err := Emit(root)
	require.NoError(t, err)
	text := string(out)

	// header_up appears before header_down (catalogue order), both after uri.
	iUp := strings.Index(text, "header_up")
	iDown := strings.Index(text, "header_down")
	require.Positive(t, iUp)
	require.Positive(t, iDown)
	assert.Less(t, iUp, iDown)

	// Removed key and its comment are gone.
	assert.NotContains(t, text, "custom_config")
	assert.NotContains(t, text, "comment on custom_config")

	goldenCompare(t, "addremove.golden.yaml", out)
}

const handleSrc = `sites:
  - sitename: shop
    domains: shop.example
    encode: gzip
    handle:
      - mode: path
        # inner comment in handle item
        matcher: /api
        custom_config: proxy
`

func TestPatch_handleListReplacedWhole(t *testing.T) {
	root := mustParse(t, handleSrc)
	entry, ok := Find(root, Locator{Section: "sites", Name: "shop"})
	require.True(t, ok)
	cur, ok := Value(entry.Value).(map[string]any)
	require.True(t, ok)

	cur["encode"] = "gzip"
	cur["handle"] = []any{map[string]any{"mode": "path", "matcher": "/v2"}}
	_, err := Patch(root, Locator{Section: "sites", Name: "shop"}, cur, nil)
	require.NoError(t, err)

	out, err := Emit(root)
	require.NoError(t, err)
	text := string(out)
	assert.NotContains(t, text, "inner comment in handle item", "changed list is replaced whole, inner comments dropped")
	assert.Contains(t, text, "/v2")
	goldenCompare(t, "handle_changed.golden.yaml", out)
}

func TestPatch_handleListUnchangedKeepsComments(t *testing.T) {
	root := mustParse(t, handleSrc)
	entry, ok := Find(root, Locator{Section: "sites", Name: "shop"})
	require.True(t, ok)
	cur, ok := Value(entry.Value).(map[string]any)
	require.True(t, ok)

	cur["encode"] = "br" // change a scalar; leave handle identical
	_, err := Patch(root, Locator{Section: "sites", Name: "shop"}, cur, nil)
	require.NoError(t, err)

	out, err := Emit(root)
	require.NoError(t, err)
	text := string(out)
	assert.Contains(t, text, "inner comment in handle item", "unchanged list keeps its inner comments")
	assert.Contains(t, text, "encode: br")
	goldenCompare(t, "handle_unchanged.golden.yaml", out)
}

// styleSrc has a literal block scalar whose first line ends in a space, which
// yaml.v3 re-emits double-quoted.
const styleSrc = "helpers:\n" +
	"  reverse_proxy:\n" +
	"    a:\n" +
	"      matcher: '*'\n" +
	"      uri: http://a:8080\n" +
	"      custom_config: |\n" +
	"        line one \n" +
	"        line two\n" +
	"    b:\n" +
	"      matcher: '*'\n" +
	"      uri: http://b:8080\n"

func TestPatch_styleChangedReported(t *testing.T) {
	root := mustParse(t, styleSrc)
	before, _ := caddyconfig.Decode([]byte(styleSrc))

	res, err := Patch(root, Locator{Section: "reverse_proxy", Name: "b"},
		map[string]any{"matcher": "*", "uri": "http://b2:8080"}, nil)
	require.NoError(t, err)

	assert.Contains(t, res.StyleChanged, "helpers.reverse_proxy.a.custom_config")

	out, err := Emit(root)
	require.NoError(t, err)
	after, _ := caddyconfig.Decode(out)
	assert.Equal(t, before.ReverseProxies["a"].CustomConfig, after.ReverseProxies["a"].CustomConfig,
		"decoded block-scalar value is unchanged despite the style change")
}

const sitesDupSrc = `sites:
  - sitename: dup
    domains: a.example
  - sitename: dup
    domains: b.example
  - sitename: uniq
    domains: c.example
  - sitename: ""
    domains: d.example
`

func TestSites_findAndAmbiguous(t *testing.T) {
	root := mustParse(t, sitesDupSrc)

	entry, ok := Find(root, Locator{Section: "sites", Name: "uniq"})
	assert.True(t, ok)
	assert.Equal(t, 2, entry.Index)

	_, ok = Find(root, Locator{Section: "sites", Name: ""})
	assert.False(t, ok, "Find returns false for an empty sitename")

	_, err := Patch(root, Locator{Section: "sites", Name: "dup"}, map[string]any{"domains": "x"}, nil)
	assert.ErrorIs(t, err, ErrAmbiguous)

	// List reports every name as found, including the duplicate and the empty one.
	names := Names(root)["sites"]
	assert.Equal(t, []string{"dup", "dup", "uniq", ""}, names)
}

func TestPatch_noteSetAndClear(t *testing.T) {
	root := mustParse(t, commentsSrc)
	set := "fresh note"
	_, err := Patch(root, Locator{Section: "reverse_proxy", Name: "edited"},
		map[string]any{"matcher": "*", "uri": "http://old:8080"}, &set)
	require.NoError(t, err)
	e, _ := Find(root, Locator{Section: "reverse_proxy", Name: "edited"})
	assert.Equal(t, "fresh note", Note(e))

	clear := ""
	_, err = Patch(root, Locator{Section: "reverse_proxy", Name: "edited"},
		map[string]any{"matcher": "*", "uri": "http://old:8080"}, &clear)
	require.NoError(t, err)
	e, _ = Find(root, Locator{Section: "reverse_proxy", Name: "edited"})
	assert.Equal(t, "", Note(e))
}
