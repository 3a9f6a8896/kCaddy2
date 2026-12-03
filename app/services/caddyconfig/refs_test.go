package caddyconfig

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func refsOf(t *testing.T, data []byte) []Ref {
	t.Helper()
	res := Lint(data, LintOptions{})
	require.NotNil(t, res.Doc, describe(res.Issues))
	return References(res.Doc, res.Root)
}

func TestReferences(t *testing.T) {
	data := lintFixture(t, "refs.yaml")
	res := Lint(data, LintOptions{})
	require.False(t, res.HasErrors(), describe(res.Issues))
	got := References(res.Doc, res.Root)

	field := func(from, key, section, name string, line, column int) Ref {
		return Ref{FromPath: from, Field: key, TargetSection: section, TargetName: name, Kind: "field", Rewritable: true, Line: line, Column: column}
	}
	want := []Ref{
		field("honeypot", "sites", "sites", "shop", 3, 7),

		field("Caddyfile", "headers_template", "headers", "secure", 32, 21),
		field("Caddyfile", "filters_templates", "filters", "bots", 34, 7),
		// The glob names every matching key and cannot be rewritten for one of them.
		{FromPath: "Caddyfile", Field: "matchers_templates", TargetSection: "matchers", TargetName: "api_matcher", Kind: "glob", Line: 35, Column: 23},
		{FromPath: "Caddyfile", Field: "matchers_templates", TargetSection: "matchers", TargetName: "api_v2", Kind: "glob", Line: 35, Column: 23},
		field("Caddyfile", "reverse_proxy_template", "reverse_proxy", "app", 36, 27),

		// @api is the at-name of the matcher under the key api_matcher.
		{FromPath: "Caddyfile.handle[0]", Field: "matcher", TargetSection: "matchers", TargetName: "api_matcher", Kind: "at_name", Rewritable: true, Line: 38, Column: 16},
		field("Caddyfile.handle[0]", "headers_template", "headers", "secure", 39, 25),
		field("Caddyfile.handle[0]", "matchers_templates", "matchers", "api_matcher", 41, 11),
		field("Caddyfile.handle[0]", "reverse_proxy_template", "reverse_proxy", "app", 42, 31),

		field("helpers.reverse_proxy.app", "matchers_templates", "matchers", "static", 28, 11),

		field("sites[0]", "headers_template", "headers", "secure", 46, 23),
		field("sites[0]", "filters_templates", "filters", "bots", 48, 9),
		field("sites[0]", "matchers_templates", "matchers", "api_v2", 50, 9),
		field("sites[0]", "reverse_proxy_template", "reverse_proxy", "app", 51, 29),
		// "handle @api {" in the text; "user@api.example" is not a token.
		{FromPath: "sites[0]", Field: "custom_config", TargetSection: "matchers", TargetName: "api_matcher", Kind: "raw_text", Line: 52, Column: 20},

		// A matcher written as a bare clause list: its at-name is its key.
		{FromPath: "sites[0].handle[0]", Field: "matcher", TargetSection: "matchers", TargetName: "api_v2", Kind: "at_name", Rewritable: true, Line: 58, Column: 18},
		field("sites[0].handle[0]", "headers_template", "headers", "secure", 59, 27),
		field("sites[0].handle[0]", "matchers_templates", "matchers", "static", 61, 13),
		field("sites[0].handle[0]", "reverse_proxy_template", "reverse_proxy", "app", 62, 33),
	}
	assert.ElementsMatch(t, want, got)
	assert.Equal(t, got, References(res.Doc, res.Root), "the order is stable")

	for _, ref := range got {
		if ref.Kind == "raw_text" {
			assert.Equal(t, "sites[0]", ref.FromPath, "only the @api token is a reference")
		}
	}
}

func TestMatcherIdentities(t *testing.T) {
	res := Lint(lintFixture(t, "refs.yaml"), LintOptions{})
	assert.Equal(t, []MatcherIdentity{
		{Key: "api_matcher", AtName: "api"}, // object form with a name
		{Key: "api_v2", AtName: "api_v2"},   // bare clause list
		{Key: "static", AtName: "static"},
	}, MatcherIdentities(res.Doc))

	// The object form without a name falls back to the key, as the compiler does.
	unnamed := Lint([]byte("helpers:\n  matchers:\n    api:\n      name: \"  \"\n      clauses:\n        - path: /api/*\n"), LintOptions{})
	assert.Equal(t, []MatcherIdentity{{Key: "api", AtName: "api"}}, MatcherIdentities(unnamed.Doc))

	assert.Nil(t, MatcherIdentities(nil))
}

func TestReferences_matcherForms(t *testing.T) {
	const head = "Caddyfile:\n  import_folders: [sites-enabled]\n"
	const site = "sites:\n  - sitename: shop\n    domains: shop.example\n"

	t.Run("a key is not an at-name", func(t *testing.T) {
		got := refsOf(t, []byte(head+"helpers:\n  matchers:\n    api_matcher:\n      name: api\n      clauses:\n        - path: /api/*\n"+
			site+"    handle:\n      - matcher: \"@api_matcher\"\n"))
		assert.Empty(t, got)
	})

	t.Run("an at-name in a value with more tokens is not rewritable", func(t *testing.T) {
		got := refsOf(t, []byte(head+"helpers:\n  matchers:\n    api:\n      - path: /api/*\n"+
			site+"    response_matcher: \"@api\"\n    rewrites:\n      - matcher: \"@api  @api\"\n        rewrite_to: /v2\n"))
		assert.Equal(t, []Ref{
			{FromPath: "sites[0]", Field: "response_matcher", TargetSection: "matchers", TargetName: "api", Kind: "at_name", Rewritable: true, Line: 10, Column: 23},
			{FromPath: "sites[0].rewrites[0]", Field: "matcher", TargetSection: "matchers", TargetName: "api", Kind: "at_name", Rewritable: false, Line: 12, Column: 18},
		}, got)
	})

	t.Run("two matchers with one at-name", func(t *testing.T) {
		got := refsOf(t, []byte(head+"helpers:\n  matchers:\n    api:\n      - path: /api/*\n    other:\n      name: api\n      clauses:\n        - path: /v2/*\n"+
			site+"    root:\n      matcher: \"@api\"\n      path: /srv\n"))
		require.Len(t, got, 2)
		assert.Equal(t, "api", got[0].TargetName)
		assert.Equal(t, "other", got[1].TargetName)
		assert.Equal(t, "sites[0].root", got[0].FromPath)
	})

	t.Run("matcher fields of a reverse proxy", func(t *testing.T) {
		got := refsOf(t, []byte(head+"helpers:\n  matchers:\n    down:\n      - status: 5xx\n  reverse_proxy:\n    app:\n      matcher: \"@down\"\n      uri: http://app:8080\n"+
			"      matchers_templates: \"*\"\n      transport:\n        custom_config: \"@down\"\n      handle_response:\n        - matcher: \"@down\"\n          error:\n            status: 502\n"))
		kinds := map[string]string{}
		for _, ref := range got {
			assert.Equal(t, "down", ref.TargetName)
			kinds[ref.FromPath+"."+ref.Field] = ref.Kind
		}
		assert.Equal(t, map[string]string{
			"helpers.reverse_proxy.app.matcher":                    "at_name",
			"helpers.reverse_proxy.app.matchers_templates":         "glob",
			"helpers.reverse_proxy.app.transport.custom_config":    "raw_text",
			"helpers.reverse_proxy.app.handle_response[0].matcher": "at_name",
		}, kinds)
	})

	t.Run("globs in a list, and names that do not exist", func(t *testing.T) {
		got := refsOf(t, []byte(head+"  headers_template: gone\n  matchers_templates:\n    - \"api_?\"\n    - gone\n    - \"\"\n"+
			"helpers:\n  matchers:\n    api_1:\n      - path: /1\n    api_22:\n      - path: /22\n"))
		assert.Equal(t, []Ref{
			{FromPath: "Caddyfile", Field: "headers_template", TargetSection: "headers", TargetName: "gone", Kind: "field", Rewritable: true, Line: 3, Column: 21},
			{FromPath: "Caddyfile", Field: "matchers_templates", TargetSection: "matchers", TargetName: "api_1", Kind: "glob", Line: 5, Column: 7},
			{FromPath: "Caddyfile", Field: "matchers_templates", TargetSection: "matchers", TargetName: "gone", Kind: "field", Rewritable: true, Line: 6, Column: 7},
		}, got)
	})

	t.Run("custom_caddyfile is a path, not text", func(t *testing.T) {
		got := refsOf(t, []byte("Caddyfile:\n  custom_caddyfile: \"@api\"\n  custom_config: |\n    handle @api {\n    }\n    handle @api {\n    }\n"+
			"helpers:\n  matchers:\n    api:\n      - path: /api/*\n"))
		assert.Equal(t, []Ref{
			{FromPath: "Caddyfile", Field: "custom_config", TargetSection: "matchers", TargetName: "api", Kind: "raw_text", Line: 3, Column: 18},
		}, got)
	})

	t.Run("only whole tokens", func(t *testing.T) {
		got := refsOf(t, []byte(head+"  custom_config: |\n    # mail user@api, see @apiary and @api.example\n    respond @ 200\n"+
			"helpers:\n  matchers:\n    api:\n      - path: /api/*\n"+site+"    response_matcher: \"/@api\"\n"))
		assert.Empty(t, got)
	})

	t.Run("honeypot sites", func(t *testing.T) {
		all := refsOf(t, []byte(head+"honeypot:\n  sites: all\n"+site))
		assert.Empty(t, all)
		listed := refsOf(t, []byte(head+"honeypot:\n  sites: [shop, blog]\n"+site))
		require.Len(t, listed, 2)
		assert.Equal(t, Ref{FromPath: "honeypot", Field: "sites", TargetSection: "sites", TargetName: "blog", Kind: "field", Rewritable: true, Line: 4, Column: 17}, listed[1])
	})
}

func TestReferences_withoutADocument(t *testing.T) {
	assert.Nil(t, References(nil, nil))

	res := Lint(lintFixture(t, "refs.yaml"), LintOptions{})
	assert.Nil(t, References(res.Doc, nil))

	// Without the decoded document there are no matcher names to resolve:
	// the references by key remain.
	for _, ref := range References(nil, res.Root) {
		assert.Equal(t, "field", ref.Kind)
	}
	assert.Len(t, References(nil, res.Root), 15)
}

func TestReferences_fragment(t *testing.T) {
	res := LintFragment("sites", "shop", []byte("sitename: shop\ndomains: shop.example\nheaders_template: secure\n"), LintOptions{})
	assert.Equal(t, []Ref{
		{FromPath: "sites[0]", Field: "headers_template", TargetSection: "headers", TargetName: "secure", Kind: "field", Rewritable: true, Line: 3, Column: 19},
	}, References(res.Doc, res.Root))
}
