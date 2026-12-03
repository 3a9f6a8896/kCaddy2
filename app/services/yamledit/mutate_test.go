package yamledit

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const insertSrc = `helpers:
  headers:
    default:
      defer: true
      set:
        - 'Server: nginx'
`

func TestInsertRemove_roundTrip(t *testing.T) {
	root := mustParse(t, insertSrc)
	baseOut, err := Emit(root)
	require.NoError(t, err)
	baseDoc, baseIssues := caddyconfig.Decode(baseOut)

	val, err := FromValue(map[string]any{"defer": false, "set": []any{"X: y"}})
	require.NoError(t, err)
	require.NoError(t, Insert(root, Locator{Section: "headers", Name: "extra"}, val, "a new profile"))

	afterInsert, _ := caddyconfig.Decode(mustEmit(t, root))
	assert.Contains(t, afterInsert.Headers, "extra")

	// Inserting an existing name fails.
	val2, _ := FromValue(map[string]any{"defer": true})
	assert.ErrorIs(t, Insert(root, Locator{Section: "headers", Name: "extra"}, val2, ""), ErrExists)

	removed, note, err := Remove(root, Locator{Section: "headers", Name: "extra"})
	require.NoError(t, err)
	assert.NotNil(t, removed)
	assert.Equal(t, "a new profile", note)

	// The tree is decode-equal to the baseline again.
	out, err := Emit(root)
	require.NoError(t, err)
	gotDoc, gotIssues := caddyconfig.Decode(out)
	assert.Equal(t, baseDoc, gotDoc)
	assert.Equal(t, zeroPos(baseIssues), zeroPos(gotIssues))
}

func TestInsert_createsHelpersPath(t *testing.T) {
	root := mustParse(t, "Caddyfile:\n  import_folders:\n    - sites-enabled\n")
	val, err := FromValue(map[string]any{"defer": true, "set": []any{"Server: nginx"}})
	require.NoError(t, err)
	require.NoError(t, Insert(root, Locator{Section: "headers", Name: "h1"}, val, ""))

	doc, _ := caddyconfig.Decode(mustEmit(t, root))
	assert.Contains(t, doc.Headers, "h1")
}

func TestRemove_missing(t *testing.T) {
	root := mustParse(t, insertSrc)
	_, _, err := Remove(root, Locator{Section: "headers", Name: "nope"})
	assert.ErrorIs(t, err, ErrNotFound)
}

const renameSrc = `Caddyfile:
  import_folders:
    - sites-enabled
  matchers_templates: 'api*'
helpers:
  matchers:
    api:
      - path: /api/*
    other:
      name: keep
      clauses:
        - path: /v2/*
sites:
  - sitename: s1
    domains: s1.example
    matchers_templates:
      - api
    handle:
      - mode: path
        matcher: /x
        matchers_templates:
          - api
  - sitename: s2
    domains: s2.example
    matchers_templates:
      - api
    custom_config: |
      handle @api {
      }
`

func TestRename_matcherRewritesAndReports(t *testing.T) {
	root := mustParse(t, renameSrc)
	refs := refsOf(t, renameSrc, root)

	res, err := Rename(root, Locator{Section: "matchers", Name: "api"}, "api_renamed", refs)
	require.NoError(t, err)

	assert.Equal(t, 3, res.Rewritten, "two sites and one handle reference the matcher by key")
	require.Len(t, res.Unrewritten, 2)
	kinds := map[string]bool{}
	for _, r := range res.Unrewritten {
		kinds[r.Kind] = true
	}
	assert.True(t, kinds[caddyconfig.RefGlob], "glob ref reported")
	assert.True(t, kinds[caddyconfig.RefRawText], "raw text @name ref reported")

	doc, _ := caddyconfig.Decode(mustEmit(t, root))
	assert.Contains(t, doc.Matchers, "api_renamed")
	assert.NotContains(t, doc.Matchers, "api")
	assert.Equal(t, []string{"api_renamed"}, doc.Sites[0].MatchersTemplates)
	assert.Equal(t, []string{"api_renamed"}, doc.Sites[1].MatchersTemplates)
	assert.Equal(t, []string{"api_renamed"}, doc.Sites[0].Handle[0].MatchersTemplates)
	// glob text and raw @api text are unchanged.
	assert.Equal(t, "api*", doc.Caddyfile.MatchersTemplates)
	assert.Contains(t, doc.Sites[1].CustomConfig, "@api")
	assert.NotContains(t, doc.Sites[1].CustomConfig, "@api_renamed")
}

func TestRename_duplicateTargetAndSingleton(t *testing.T) {
	root := mustParse(t, renameSrc)
	refs := refsOf(t, renameSrc, root)

	_, err := Rename(root, Locator{Section: "matchers", Name: "api"}, "other", refs)
	assert.ErrorIs(t, err, ErrExists)

	_, err = Rename(root, Locator{Section: "coraza", Name: "default"}, "x", nil)
	assert.Error(t, err, "singletons cannot be renamed")
}

const renameExplicitSrc = `Caddyfile:
  import_folders:
    - sites-enabled
helpers:
  matchers:
    m:
      name: mymatch
      clauses:
        - path: /api/*
sites:
  - sitename: s
    domains: s.example
    response_matcher: '@mymatch'
    matchers_templates:
      - m
`

func TestRename_matcherWithExplicitNameLeavesAtName(t *testing.T) {
	root := mustParse(t, renameExplicitSrc)
	refs := refsOf(t, renameExplicitSrc, root)

	res, err := Rename(root, Locator{Section: "matchers", Name: "m"}, "m2", refs)
	require.NoError(t, err)

	assert.Equal(t, 1, res.Rewritten, "only the key-valued matchers_templates ref is rewritten")
	assert.Empty(t, res.Unrewritten, "the at-name ref is neither rewritten nor reported")

	doc, _ := caddyconfig.Decode(mustEmit(t, root))
	assert.Contains(t, doc.Matchers, "m2")
	assert.Equal(t, []string{"m2"}, doc.Sites[0].MatchersTemplates)
	assert.Equal(t, "@mymatch", doc.Sites[0].ResponseMatcher, "the at-name is unchanged")
}

func mustEmit(t *testing.T, root *yaml.Node) []byte {
	t.Helper()
	out, err := Emit(root)
	require.NoError(t, err)
	return out
}
