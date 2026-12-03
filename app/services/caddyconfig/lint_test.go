package caddyconfig

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const edgeFixture = "../../../testing/e2e/edge/fixtures/generated/kcaddy.edge.yaml"

// lintOnlyCodes are the codes Lint adds. Every other code it reports comes
// from Decode, Validate or ValidateRootJail.
var lintOnlyCodes = map[string]bool{
	"doc.oversize": true, "doc.control_chars": true, "doc.multidoc": true, "doc.anchors": true,
	"yaml.tabs": true, "yaml.duplicate_key": true, "yaml.indent": true,
	"section.empty": true, "headers.empty": true, "profile.name": true, "value.pattern": true,
	"xref.matcher_at":    true,
	"scope.out_of_scope": true, "scope.empty": true, "template.name_mismatch": true,
}

func lintFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "lint", name))
	require.NoError(t, err)
	return data
}

func issueAt(issues []Issue, code, path string) (Issue, bool) {
	for _, iss := range issues {
		if iss.Code == code && iss.Path == path {
			return iss, true
		}
	}
	return Issue{}, false
}

func issuesWithCode(issues []Issue, code string) []Issue {
	var out []Issue
	for _, iss := range issues {
		if iss.Code == code {
			out = append(out, iss)
		}
	}
	return out
}

func describe(issues []Issue) string {
	var b strings.Builder
	for _, iss := range issues {
		b.WriteString("\n  " + string(iss.Severity) + " " + iss.Code + " at " + iss.Path)
	}
	return b.String()
}

// designCodes is the code list of the design canvas linter (design review finding
// A.11). A <section> entry stands for one code per design section.
var designCodes = []string{
	"doc.control_chars", "doc.oversize", "doc.multidoc", "doc.anchors",
	"yaml.tabs", "yaml.indent", "yaml.syntax", "yaml.orphan", "yaml.duplicate_key", "yaml.list_orphan",
	"yaml.section_scalar", "yaml.object_scalar",
	"<section>.unknown_key", "root.bool", "list.kind", "<section>.required", "number.type", "number.range",
	"enum.value", "value.pattern", "paths.segment",
	"matcher.clause_kind", "matcher.unknown_clause", "matcher.clause_string", "matcher.protocol",
	"matcher.header_value", "handle.kind", "handle.mode", "respond.code", "list.item_type", "list.item_empty",
	"list.item_pattern", "list.item_enum", "path.traversal",
	"caddyfile.import_required", "headers.empty", "rpx.hr_status", "filters.list_required", "filters.source_ua",
	"filters.source_value", "matcher.empty", "sites.domains",
	"root.unknown_key", "scope.out_of_scope", "scope.empty", "section.empty", "sites.sitename_dup",
	"object.duplicate", "profile.name", "object.empty", "xref.<section>",
}

// TestDesignLintCodeMapping holds one row per design code and server code it
// maps to: linting the fixture must report the server code at the path.
func TestDesignLintCodeMapping(t *testing.T) {
	rows := []struct {
		design, server string
		fixture, path  string
		fragment       string // section id: the fixture is a fragment named "web"
		maxBytes       int
		noLine         bool // about the input as a whole, not a place in it
	}{
		{design: "doc.control_chars", server: "doc.control_chars", fixture: "doc_control_chars.yaml", path: "<root>"},
		{design: "doc.oversize", server: "doc.oversize", fixture: "valid.yaml", path: "<root>", maxBytes: 16, noLine: true},
		{design: "doc.multidoc", server: "doc.multidoc", fixture: "doc_multidoc.yaml", path: "<root>"},
		{design: "doc.anchors", server: "doc.anchors", fixture: "doc_anchors.yaml", path: "helpers.headers.base"},
		{design: "yaml.tabs", server: "yaml.tabs", fixture: "yaml_tabs.yaml", path: "<root>"},
		{design: "yaml.indent", server: "yaml.indent", fixture: "yaml_indent.yaml", path: "Caddyfile.import_folders"},
		{design: "yaml.duplicate_key", server: "yaml.duplicate_key", fixture: "yaml_duplicate_key.yaml", path: "Caddyfile.encode"},
		{design: "section.empty", server: "section.empty", fixture: "section_empty.yaml", path: "sites"},
		{design: "headers.empty", server: "headers.empty", fixture: "headers_empty.yaml", path: "helpers.headers.bare"},
		{design: "scope.out_of_scope", server: "scope.out_of_scope", fixture: "frag_headers_out_of_scope.yaml", path: "helpers.headers.web.sites", fragment: "headers"},
		{design: "scope.empty", server: "scope.empty", fixture: "frag_empty.yaml", path: "helpers.headers.web", fragment: "headers", noLine: true},
		{design: "value.pattern", server: "value.pattern", fixture: "value_pattern.yaml", path: "Caddyfile.import_folders[0]"},

		{design: "yaml.syntax", server: "yaml.parse", fixture: "yaml_syntax.yaml", path: "<root>"},
		{design: "yaml.orphan", server: "yaml.parse", fixture: "yaml_orphan.yaml", path: "<root>"},
		{design: "yaml.list_orphan", server: "yaml.parse", fixture: "yaml_list_orphan.yaml", path: "<root>"},

		{design: "yaml.section_scalar", server: "paths.kind", fixture: "section_scalar.yaml", path: "paths"},
		{design: "yaml.section_scalar", server: "helpers.kind", fixture: "section_scalar_helpers.yaml", path: "helpers"},
		{design: "yaml.section_scalar", server: "headers.kind", fixture: "section_scalar.yaml", path: "helpers.headers"},
		{design: "yaml.section_scalar", server: "filters.kind", fixture: "section_scalar.yaml", path: "helpers.filters"},
		{design: "yaml.section_scalar", server: "matchers.kind", fixture: "section_scalar.yaml", path: "helpers.matchers"},
		{design: "yaml.section_scalar", server: "rpx.kind", fixture: "section_scalar.yaml", path: "helpers.reverse_proxy"},
		{design: "yaml.section_scalar", server: "caddyfile.kind", fixture: "section_scalar.yaml", path: "Caddyfile"},
		{design: "yaml.section_scalar", server: "sites.kind", fixture: "section_scalar.yaml", path: "sites"},

		{design: "yaml.object_scalar", server: "headers.profile_kind", fixture: "object_scalar.yaml", path: "helpers.headers.web"},
		{design: "yaml.object_scalar", server: "filters.profile_kind", fixture: "object_scalar.yaml", path: "helpers.filters.bots"},
		{design: "yaml.object_scalar", server: "matcher.profile_kind", fixture: "object_scalar.yaml", path: "helpers.matchers.api"},
		{design: "yaml.object_scalar", server: "rpx.profile_kind", fixture: "object_scalar.yaml", path: "helpers.reverse_proxy.app"},
		{design: "yaml.object_scalar", server: "sites.site_kind", fixture: "object_scalar.yaml", path: "sites[0]"},

		{design: "<section>.unknown_key", server: "paths.unknown_key", fixture: "unknown_keys.yaml", path: "paths.cache"},
		{design: "<section>.unknown_key", server: "helpers.unknown_key", fixture: "unknown_keys.yaml", path: "helpers.snippets"},
		{design: "<section>.unknown_key", server: "headers.unknown_key", fixture: "unknown_keys.yaml", path: "helpers.headers.web.add"},
		{design: "<section>.unknown_key", server: "filters.unknown_key", fixture: "unknown_keys.yaml", path: "helpers.filters.bots.mode"},
		{design: "<section>.unknown_key", server: "matcher.unknown_key", fixture: "unknown_keys.yaml", path: "helpers.matchers.api.label"},
		{design: "<section>.unknown_key", server: "rpx.unknown_key", fixture: "unknown_keys.yaml", path: "helpers.reverse_proxy.app.timeout"},
		{design: "<section>.unknown_key", server: "caddyfile.unknown_key", fixture: "unknown_keys.yaml", path: "Caddyfile.banner"},
		{design: "<section>.unknown_key", server: "sites.unknown_key", fixture: "unknown_keys.yaml", path: "sites[0].owner"},

		{design: "root.unknown_key", server: "root.unknown_key", fixture: "unknown_keys.yaml", path: "plugins"},
		{design: "root.bool", server: "root.bool", fixture: "root_bool.yaml", path: "force_rebuild"},
		{design: "list.kind", server: "list.kind", fixture: "lists.yaml", path: "Caddyfile.filters_templates"},
		{design: "list.item_type", server: "list.item_type", fixture: "lists.yaml", path: "helpers.headers.web.set[1]"},
		{design: "paths.segment", server: "paths.segment", fixture: "paths_segment.yaml", path: "paths.www"},
		{design: "matcher.clause_kind", server: "matcher.clause_kind", fixture: "matcher_clauses.yaml", path: "helpers.matchers.kind[0]"},
		{design: "matcher.unknown_clause", server: "matcher.unknown_clause", fixture: "matcher_clauses.yaml", path: "helpers.matchers.unknown[0]"},
		{design: "matcher.clause_string", server: "matcher.clause_string", fixture: "matcher_clauses.yaml", path: "helpers.matchers.string[0].host"},
		{design: "matcher.protocol", server: "matcher.protocol", fixture: "matcher_clauses.yaml", path: "helpers.matchers.protocol[0].protocol"},
		{design: "matcher.header_value", server: "matcher.header_value", fixture: "matcher_clauses.yaml", path: "helpers.matchers.header[0].header.X-Api"},
		{design: "handle.kind", server: "handle.kind", fixture: "handles.yaml", path: "Caddyfile.handle"},
		{design: "handle.mode", server: "handle.mode", fixture: "handles.yaml", path: "sites[0].handle[0].mode"},
		{design: "respond.code", server: "respond.code", fixture: "handles.yaml", path: "sites[0].handle[0].respond.code"},
		{design: "caddyfile.import_required", server: "caddyfile.import_required", fixture: "import_required.yaml", path: "Caddyfile.import_folders"},
		{design: "rpx.hr_status", server: "rpx.hr_status", fixture: "hr_status.yaml", path: "helpers.reverse_proxy.app.handle_response.error.status"},
		{design: "filters.list_required", server: "filters.list_required", fixture: "filters.yaml", path: "helpers.filters.nolist"},
		{design: "filters.source_ua", server: "filters.source_ua", fixture: "filters.yaml", path: "helpers.filters.uasource.source"},
		{design: "filters.source_value", server: "filters.source_value", fixture: "filters.yaml", path: "helpers.filters.badsource.source"},
		{design: "matcher.empty", server: "matcher.empty", fixture: "matcher_clauses.yaml", path: "helpers.matchers.empty"},
		{design: "sites.domains", server: "sites.domains", fixture: "sites.yaml", path: "sites[0].domains"},
		{design: "sites.sitename_dup", server: "sites.sitename_dup", fixture: "sites.yaml", path: "sites[1].sitename"},

		{design: "<section>.required", server: "rpx.uri", fixture: "required.yaml", path: "helpers.reverse_proxy.app.uri"},
		{design: "<section>.required", server: "sites.sitename", fixture: "required.yaml", path: "sites[0].sitename"},
		{design: "<section>.required", server: "root.path", fixture: "required.yaml", path: "sites[0].root.path"},
		{design: "<section>.required", server: "rewrite.to", fixture: "required.yaml", path: "sites[0].rewrites[0].rewrite_to"},

		{design: "number.type", server: "http.port", fixture: "numbers.yaml", path: "Caddyfile.http.http_port"},
		{design: "number.type", server: "error.status", fixture: "numbers.yaml", path: "Caddyfile.error[0].status"},
		// A coraza value that is not an integer is coraza.type; only the range rule is coraza.positive_int.
		{design: "number.type", server: "coraza.type", fixture: "numbers.yaml", path: "coraza.rotation.max_size_mb"},
		{design: "number.range", server: "http.port", fixture: "numbers.yaml", path: "Caddyfile.http.https_port"},
		{design: "number.range", server: "error.status", fixture: "numbers.yaml", path: "Caddyfile.error[1].status"},
		{design: "number.range", server: "coraza.positive_int", fixture: "numbers.yaml", path: "coraza.rotation.keep"},

		{design: "enum.value", server: "filters.type", fixture: "enums.yaml", path: "helpers.filters.bots.type"},
		{design: "enum.value", server: "filters.kind", fixture: "enums.yaml", path: "helpers.filters.bots.kind"},
		{design: "enum.value", server: "tls.value", fixture: "enums.yaml", path: "Caddyfile.tls"},

		{design: "list.item_empty", server: "headers.strip_empty", fixture: "list_items.yaml", path: "helpers.headers.web.strip[0]"},
		{design: "list.item_empty", server: "filters.list_item", fixture: "list_items.yaml", path: "helpers.filters.bots.list[0]"},
		{design: "list.item_pattern", server: "headers.set_kv", fixture: "list_items.yaml", path: "helpers.headers.web.set[1]"},
		{design: "list.item_enum", server: "filters.source_value", fixture: "list_items.yaml", path: "helpers.filters.bots.source[0]"},

		{design: "path.traversal", server: "caddyfile.import_dotdot", fixture: "path_traversal.yaml", path: "Caddyfile.import_folders[0]"},
		{design: "path.traversal", server: "filters.list_file_path", fixture: "path_traversal.yaml", path: "helpers.filters.bots.list_file"},

		{design: "object.duplicate", server: "yaml.duplicate_key", fixture: "object_duplicate.yaml", path: "helpers.headers.web"},

		{design: "profile.name", server: "profile.name", fixture: "profile_names.yaml", path: "helpers.headers.web-default"},
		{design: "profile.name", server: "profile.name", fixture: "profile_names.yaml", path: "helpers.filters.bad.bots"},
		{design: "profile.name", server: "matcher.profile_name", fixture: "profile_names.yaml", path: "helpers.matchers.api-v1"},
		{design: "profile.name", server: "matcher.profile_name", fixture: "profile_names.yaml", path: "helpers.reverse_proxy.app-1"},

		{design: "object.empty", server: "headers.empty", fixture: "object_empty.yaml", path: "helpers.headers.web"},
		{design: "object.empty", server: "filters.list_required", fixture: "object_empty.yaml", path: "helpers.filters.bots"},
		{design: "object.empty", server: "matcher.empty", fixture: "object_empty.yaml", path: "helpers.matchers.api"},
		{design: "object.empty", server: "rpx.uri", fixture: "object_empty.yaml", path: "helpers.reverse_proxy.app.uri"},

		{design: "xref.<section>", server: "xref.headers", fixture: "xref.yaml", path: "Caddyfile.headers_template"},
		{design: "xref.<section>", server: "xref.filters", fixture: "xref.yaml", path: "Caddyfile.filters_templates"},
		{design: "xref.<section>", server: "xref.matcher", fixture: "xref.yaml", path: "sites[0].matchers_templates"},
		{design: "xref.<section>", server: "xref.rpx", fixture: "xref.yaml", path: "sites[0].reverse_proxy_template"},
	}

	toNew, toExisting := map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		if lintOnlyCodes[row.server] {
			toNew[row.design] = true
		} else {
			toExisting[row.design] = true
		}
		t.Run(row.design+"/"+row.server+"/"+row.path, func(t *testing.T) {
			data := lintFixture(t, row.fixture)
			opts := LintOptions{MaxBytes: row.maxBytes}
			var res LintResult
			if row.fragment != "" {
				res = LintFragment(row.fragment, "web", data, opts)
			} else {
				res = Lint(data, opts)
			}
			iss, ok := issueAt(res.Issues, row.server, row.path)
			require.True(t, ok, "want %s at %s, got:%s", row.server, row.path, describe(res.Issues))
			if !row.noLine {
				assert.Positive(t, iss.Line, "%s at %s has no line", row.server, row.path)
			}
		})
	}

	// Every design code has a row, and the split below is the one reported.
	var onlyNew, onlyExisting, both, unmapped []string
	for _, code := range designCodes {
		switch {
		case toNew[code] && toExisting[code]:
			both = append(both, code)
		case toNew[code]:
			onlyNew = append(onlyNew, code)
		case toExisting[code]:
			onlyExisting = append(onlyExisting, code)
		default:
			unmapped = append(unmapped, code)
		}
	}
	assert.Empty(t, unmapped, "design codes without a row")
	assert.Len(t, designCodes, 51)
	assert.Len(t, onlyExisting, 36, "design codes mapped to existing server codes only")
	assert.Len(t, onlyNew, 13, "design codes mapped to new server codes only")
	assert.Equal(t, []string{"profile.name", "object.empty"}, both, "design codes mapped to both")
	for _, row := range rows {
		assert.Contains(t, designCodes, row.design, "row for a code the design does not have")
	}
}

// TestLintNewCodes has one case per code Lint adds.
func TestLintNewCodes(t *testing.T) {
	type want struct {
		path         string
		line, column int // column 0 is not checked
	}
	cases := []struct {
		code     string
		fixture  string
		fragment string // section id; the fragment is named "web" unless name is set
		name     string
		opts     LintOptions
		severity Severity
		want     []want
		absent   []string // paths that must not carry the code
	}{
		{code: "doc.oversize", fixture: "valid.yaml", opts: LintOptions{MaxBytes: 16}, severity: SeverityError,
			want: []want{{path: "<root>"}}},
		{code: "doc.control_chars", fixture: "doc_control_chars.yaml", severity: SeverityWarning,
			want: []want{{path: "<root>", line: 3, column: 12}}},
		{code: "doc.multidoc", fixture: "doc_multidoc.yaml", severity: SeverityError,
			want: []want{{path: "<root>", line: 4, column: 1}}},
		{code: "doc.anchors", fixture: "doc_anchors.yaml", severity: SeverityError,
			want: []want{{path: "helpers.headers.base", line: 3, column: 11}, {path: "helpers.headers.copy", line: 6, column: 11}}},
		{code: "yaml.tabs", fixture: "yaml_tabs.yaml", severity: SeverityError,
			want: []want{{path: "<root>", line: 3, column: 1}}},
		{code: "yaml.duplicate_key", fixture: "yaml_duplicate_key.yaml", severity: SeverityError,
			want: []want{{path: "Caddyfile.encode", line: 5, column: 3}}},
		{code: "yaml.indent", fixture: "yaml_indent.yaml", severity: SeverityWarning,
			want: []want{{path: "Caddyfile.import_folders", line: 2, column: 4}, {path: "Caddyfile.import_folders[0]", line: 3, column: 8}}},
		{code: "section.empty", fixture: "section_empty.yaml", severity: SeverityWarning,
			want: []want{{path: "helpers.headers", line: 5}, {path: "helpers.filters", line: 6}, {path: "sites", line: 7}}},
		{code: "headers.empty", fixture: "headers_empty.yaml", severity: SeverityWarning,
			want: []want{{path: "helpers.headers.bare", line: 3}}},
		{code: "profile.name", fixture: "profile_names.yaml", severity: SeverityWarning,
			want:   []want{{path: "helpers.headers.web-default", line: 3, column: 5}, {path: "helpers.filters.bad.bots", line: 7, column: 5}},
			absent: []string{"helpers.matchers.api-v1", "helpers.reverse_proxy.app-1"}},
		{code: "value.pattern", fixture: "value_pattern.yaml", severity: SeverityWarning,
			want: []want{
				{path: "helpers.headers.web.strip[0]", line: 5},
				{path: "helpers.reverse_proxy.app.uri", line: 8},
				{path: "helpers.reverse_proxy.app.header_up.strip[0]", line: 11},
				{path: "Caddyfile.import_folders[0]", line: 14},
				{path: "sites[0].group", line: 18},
			}},
		{code: "xref.matcher_at", fixture: "xref_matcher_at.yaml", severity: SeverityWarning,
			want:   []want{{path: "sites[0].handle[0].matcher", line: 15}},
			absent: []string{"sites[0].response_matcher", "sites[0].handle[1].matcher"}},
		{code: "scope.out_of_scope", fixture: "frag_headers_out_of_scope.yaml", fragment: "headers", severity: SeverityError,
			want: []want{{path: "helpers.headers.web.sites", line: 3, column: 1}}},
		{code: "scope.empty", fixture: "frag_empty.yaml", fragment: "headers", severity: SeverityError,
			want: []want{{path: "helpers.headers.web"}}},
		{code: "template.name_mismatch", fixture: "frag_site.yaml", fragment: "sites", name: "shop", severity: SeverityError,
			want: []want{{path: "sites[0].sitename", line: 1}}},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		seen[tc.code] = true
		t.Run(tc.code, func(t *testing.T) {
			data := lintFixture(t, tc.fixture)
			var res LintResult
			if tc.fragment != "" {
				name := tc.name
				if name == "" {
					name = "web"
				}
				res = LintFragment(tc.fragment, name, data, tc.opts)
			} else {
				res = Lint(data, tc.opts)
			}
			got := issuesWithCode(res.Issues, tc.code)
			require.Len(t, got, len(tc.want), "issues:%s", describe(res.Issues))
			for _, w := range tc.want {
				iss, ok := issueAt(got, tc.code, w.path)
				require.True(t, ok, "want %s at %s, got:%s", tc.code, w.path, describe(got))
				assert.Equal(t, tc.severity, iss.Severity, w.path)
				assert.Equal(t, w.line, iss.Line, "line of %s", w.path)
				if w.column != 0 {
					assert.Equal(t, w.column, iss.Column, "column of %s", w.path)
				}
				assert.NotEmpty(t, iss.Message)
			}
			for _, path := range tc.absent {
				_, ok := issueAt(got, tc.code, path)
				assert.False(t, ok, "%s must not be reported at %s", tc.code, path)
			}
			assert.Equal(t, tc.severity == SeverityError, res.HasErrors() && hasError(got))
		})
	}
	for code := range lintOnlyCodes {
		assert.True(t, seen[code], "no case for %s", code)
	}
}

func hasError(issues []Issue) bool {
	for _, iss := range issues {
		if iss.Severity == SeverityError {
			return true
		}
	}
	return false
}

func TestLint_tabsInsideValuesAreFine(t *testing.T) {
	// The fixture holds a tab inside a quoted value, at the start of a
	// continuation line of a quoted value, and in block scalar bodies.
	data := lintFixture(t, "tabs_in_values.yaml")
	require.Contains(t, string(data), "\n\tpage\"", "fixture lost its tabs")
	require.Contains(t, string(data), "    \trespond \"ok\tfine\"")
	res := Lint(data, LintOptions{})
	assert.Empty(t, issuesWithCode(res.Issues, "yaml.tabs"))
	assert.False(t, res.HasErrors(), describe(res.Issues))
	require.NotNil(t, res.Doc)
	assert.Equal(t, "index page", res.Doc.Caddyfile.DefaultPage)
	assert.Contains(t, res.Doc.Caddyfile.CustomConfig, "\trespond")

	inline := map[string]string{
		"tab after the value":     "Caddyfile:\n  import_folders:\t[sites-enabled]\n",
		"tab in a plain value":    "Caddyfile:\n  import_folders: [sites-enabled]\n  default_page: a\tb\n",
		"block scalar in a list":  "sites:\n  - sitename: shop\n    domains: shop.example\n    handle:\n      - custom_config: |\n          respond {\n          \tclose\n          }\n        mode: none\nCaddyfile:\n  import_folders: [sites-enabled]\n",
		"folded scalar, keep":     "Caddyfile:\n  import_folders: [sites-enabled]\n  custom_config: >+\n    a\n    \tb\n\n  encode: gzip\n",
		"blank line in a scalar":  "Caddyfile:\n  import_folders: [sites-enabled]\n  custom_config: |\n    a\n\n    \tb\n",
		"single quoted, two rows": "Caddyfile:\n  import_folders: [sites-enabled]\n  default_page: 'it''s\n\there'\n",
	}
	for name, text := range inline {
		res := Lint([]byte(text), LintOptions{})
		assert.Empty(t, issuesWithCode(res.Issues, "yaml.tabs"), name)
		assert.False(t, res.HasErrors(), "%s:%s", name, describe(res.Issues))
	}
}

func TestLint_tabsInIndentation(t *testing.T) {
	cases := map[string]struct {
		text         string
		line, column int
	}{
		"tab as indentation":          {"Caddyfile:\n\timport_folders: [sites-enabled]\n", 2, 1},
		"tab after spaces":            {"Caddyfile:\n  \timport_folders: [sites-enabled]\n", 2, 3},
		"tab before a comment":        {"Caddyfile:\n  import_folders: [sites-enabled]\n\t# note\n", 3, 1},
		"line after a block scalar":   {"Caddyfile:\n  custom_config: |\n    a\n\tencode: gzip\n", 4, 1},
		"line after a quoted scalar":  {"Caddyfile:\n  default_page: \"a\n    b\"\n\tencode: gzip\n", 4, 1},
		"quote inside a plain scalar": {"Caddyfile:\n  default_page: it's\n\tencode: gzip\n", 3, 1},
	}
	for name, tc := range cases {
		res := Lint([]byte(tc.text), LintOptions{})
		got := issuesWithCode(res.Issues, "yaml.tabs")
		require.Len(t, got, 1, "%s:%s", name, describe(res.Issues))
		assert.Equal(t, tc.line, got[0].Line, name)
		assert.Equal(t, tc.column, got[0].Column, name)
		assert.Equal(t, SeverityError, got[0].Severity, name)
	}
}

func TestLint_indent(t *testing.T) {
	// One warning per line: the list item and its first key start at the same
	// place. The second key of the item has a line of its own.
	odd := Lint([]byte("Caddyfile:\n  import_folders: [sites-enabled]\nsites:\n   - sitename: shop\n     domains: shop.example\n"), LintOptions{})
	got := issuesWithCode(odd.Issues, "yaml.indent")
	require.Len(t, got, 2, describe(odd.Issues))
	assert.Equal(t, "sites[0]", got[0].Path)
	assert.Equal(t, 4, got[0].Line)
	assert.Equal(t, "sites[0].domains", got[1].Path)
	assert.Equal(t, 5, got[1].Line)
	assert.False(t, odd.HasErrors(), describe(odd.Issues))

	fine := map[string]string{
		"four spaces":     "Caddyfile:\n    import_folders:\n        - sites-enabled\n",
		"flow collection": "Caddyfile:\n  import_folders: [sites-enabled,\n     conf.d]\n  http: {http: true,\n     https: false}\n",
		"list at the key": "Caddyfile:\n  import_folders:\n  - sites-enabled\n",
	}
	for name, text := range fine {
		res := Lint([]byte(text), LintOptions{})
		assert.Empty(t, res.Issues, "%s:%s", name, describe(res.Issues))
	}
}

func TestLint_docCheckModes(t *testing.T) {
	fixtures := map[string]string{
		"yaml.duplicate_key": "yaml_duplicate_key.yaml",
		"doc.anchors":        "doc_anchors.yaml",
		"yaml.tabs":          "yaml_tabs.yaml", // a tab-indented line that still parses
		"doc.multidoc":       "doc_multidoc.yaml",
	}
	for code, fixture := range fixtures {
		data := lintFixture(t, fixture)
		_, parseIssues := Decode(data)
		require.Empty(t, issuesWithCode(parseIssues, "yaml.parse"), "%s must parse", fixture)

		strict := issuesWithCode(Lint(data, LintOptions{DocChecks: DocChecksError}).Issues, code)
		require.NotEmpty(t, strict, code)
		for _, iss := range strict {
			assert.Equal(t, SeverityError, iss.Severity, code)
		}

		lax := Lint(data, LintOptions{DocChecks: DocChecksWarn})
		require.Len(t, issuesWithCode(lax.Issues, code), len(strict), code)
		for _, iss := range lax.Issues {
			if lintOnlyCodes[iss.Code] {
				assert.Equal(t, SeverityWarning, iss.Severity, "%s in %s", iss.Code, fixture)
			}
		}
	}
	// The zero value of the options is the strict mode.
	assert.Equal(t, DocChecksError, LintOptions{}.DocChecks)
}

func TestLint_oversize(t *testing.T) {
	atLimit := bytes.Repeat([]byte("#\n"), 1<<19)
	assert.Empty(t, issuesWithCode(Lint(atLimit, LintOptions{}).Issues, "doc.oversize"), "1 MiB is allowed")

	for _, mode := range []DocCheckMode{DocChecksError, DocChecksWarn} {
		res := Lint(append(atLimit, '#'), LintOptions{DocChecks: mode})
		require.Len(t, res.Issues, 1, "an oversize input is not parsed")
		assert.Equal(t, "doc.oversize", res.Issues[0].Code)
		assert.Equal(t, SeverityError, res.Issues[0].Severity)
		assert.True(t, res.HasErrors())
		assert.Nil(t, res.Doc)
		assert.Nil(t, res.Root)
	}
}

// sameIssues checks that got holds the issues of want and no other. A line
// Lint filled in for an issue that had none is not a difference, and an issue
// reported twice at one path with one message is reported once.
func sameIssues(t *testing.T, want, got []Issue) {
	t.Helper()
	matches := func(w, g Issue) bool {
		if w.Line == 0 {
			g.Line, g.Column = 0, 0
		}
		return w == g
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			found = found || (w.Code == g.Code && w.Path == g.Path && w.Message == g.Message && w.Severity == g.Severity)
		}
		assert.True(t, found, "Lint lost %+v", w)
	}
	for _, g := range got {
		found := false
		for _, w := range want {
			found = found || matches(w, g)
		}
		assert.True(t, found, "Lint added %+v", g)
	}
}

func existingCodes(issues []Issue) []Issue {
	var out []Issue
	for _, iss := range issues {
		if !lintOnlyCodes[iss.Code] {
			out = append(out, iss)
		}
	}
	return out
}

func TestLint_edgeFixtureKeepsValidateOutput(t *testing.T) {
	data, err := os.ReadFile(edgeFixture)
	require.NoError(t, err)
	_, want := DecodeAndValidate(data)

	res := Lint(data, LintOptions{DocChecks: DocChecksError})
	assert.Equal(t, data, res.Sanitized, "the fixture needs no sanitising")
	got := existingCodes(res.Issues)
	require.Len(t, got, len(want))
	sameIssues(t, want, got)

	for _, iss := range res.Issues {
		assert.NotEqual(t, SeverityError, iss.Severity, "%s at %s: %s", iss.Code, iss.Path, iss.Message)
	}
	assert.False(t, res.HasErrors())
	require.NotNil(t, res.Doc)
	require.NotNil(t, res.Root)
}

// Every whole-document fixture: what Decode and Validate report is what Lint
// reports under the existing codes, with the same text.
func TestLint_keepsDecodeAndValidateIssues(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "lint", "*.yaml"))
	require.NoError(t, err)
	files = append(files, filepath.Join("testdata", "valid_minimal.yaml"))
	checked := 0
	for _, file := range files {
		if strings.HasPrefix(filepath.Base(file), "frag_") {
			continue
		}
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		res := Lint(data, LintOptions{})
		_, want := DecodeAndValidate(res.Sanitized)
		t.Run(filepath.Base(file), func(t *testing.T) { sameIssues(t, want, existingCodes(res.Issues)) })
		checked++
	}
	assert.Greater(t, checked, 30)
}

func TestLint_jail(t *testing.T) {
	data := []byte("paths:\n  root: /srv/other\nCaddyfile:\n  import_folders: [sites-enabled]\n")
	_, ok := issueAt(Lint(data, LintOptions{}).Issues, "paths.root_jail", "paths.root")
	assert.False(t, ok, "no jail without a base")
	iss, ok := issueAt(Lint(data, LintOptions{JailBase: "/etc/caddy"}).Issues, "paths.root_jail", "paths.root")
	require.True(t, ok)
	assert.Equal(t, 2, iss.Line)
}

func TestLint_issuesAreSortedAndDeduplicated(t *testing.T) {
	res := Lint(lintFixture(t, "numbers.yaml"), LintOptions{})
	// The decoder reports a bad status twice, the first time with the value.
	_, raw := DecodeAndValidate(lintFixture(t, "numbers.yaml"))
	require.Len(t, issuesWithCode(raw, "error.status"), 4)
	status := issuesWithCode(res.Issues, "error.status")
	require.Len(t, status, 2)
	assert.Equal(t, "teapot", status[0].Received)

	require.True(t, sort.SliceIsSorted(res.Issues, func(i, j int) bool {
		a, b := res.Issues[i], res.Issues[j]
		return a.Line < b.Line || (a.Line == b.Line && a.Column < b.Column)
	}), describe(res.Issues))
}

func TestLint_parseErrorCarriesItsLine(t *testing.T) {
	res := Lint(lintFixture(t, "yaml_syntax.yaml"), LintOptions{})
	require.Len(t, res.Issues, 1, describe(res.Issues))
	iss := res.Issues[0]
	assert.Equal(t, "yaml.parse", iss.Code)
	assert.Equal(t, 2, iss.Line)
	assert.Contains(t, iss.Message, "line 2")
	assert.Nil(t, res.Doc)
	assert.Nil(t, res.Root)
	assert.NotEmpty(t, res.Sanitized)
}

func TestLint_contentAfterTheDocument(t *testing.T) {
	// Decode reads the first document and ignores what follows, even when it
	// is not YAML.
	data := []byte("  import_folders:\n    - sites-enabled\nCaddyfile:\n  encode: gzip\n")
	_, issues := Decode(data)
	require.Empty(t, issuesWithCode(issues, "yaml.parse"))

	got := issuesWithCode(Lint(data, LintOptions{}).Issues, "doc.multidoc")
	require.Len(t, got, 1)
	assert.Equal(t, SeverityError, got[0].Severity)
	assert.Positive(t, got[0].Line)
}

func TestLint_cyclicAnchor(t *testing.T) {
	res := Lint([]byte("a: &x [*x]\n"), LintOptions{})
	anchors := issuesWithCode(res.Issues, "doc.anchors")
	require.Len(t, anchors, 2, "the anchor and the alias")
	assert.Equal(t, "a", anchors[0].Path)
	assert.Equal(t, "a[0]", anchors[1].Path)
	assert.Nil(t, References(res.Doc, res.Root))

	merge := Lint([]byte("helpers:\n  headers:\n    base: {set: [\"A: b\"]}\n    web:\n      <<: {strip: [Server]}\n"), LintOptions{})
	_, ok := issueAt(merge.Issues, "doc.anchors", "helpers.headers.web.<<")
	assert.True(t, ok, describe(merge.Issues))
}

func TestSanitize(t *testing.T) {
	cases := map[string]struct {
		in, out string
		changed bool
	}{
		"clean":                {"a: 1\n  b:\t2\n", "a: 1\n  b:\t2\n", false},
		"empty":                {"", "", false},
		"bom":                  {"\ufeffa: 1\n", "a: 1\n", true},
		"crlf":                 {"a: 1\r\nb: 2\r\n", "a: 1\nb: 2\n", true},
		"lone cr":              {"a: 1\rb: 2", "a: 1\nb: 2", true},
		"zero width space":     {"a: x\u200by\n", "a: xy\n", true},
		"zero width, the rest": {"\u200c\u200d\u2060\ufeffa", "a", true},
		"control":              {"a\x00\x08\x0b\x0c\x0e\x1f\x7fb", "ab", true},
		"bom, crlf and zwsp":   {"\ufeffa: x\u200b\r\n", "a: x\n", true},
		"other unicode stays":  {"a: caf\u00e9 \u2028 \u00a0\n", "a: caf\u00e9 \u2028 \u00a0\n", false},
		"invalid utf-8 stays":  {"a: \xff\xfe\n", "a: \xff\xfe\n", false},
	}
	for name, tc := range cases {
		out, changed := Sanitize([]byte(tc.in))
		assert.Equal(t, tc.out, string(out), name)
		assert.Equal(t, tc.changed, changed, name)
	}
}

func TestLintFragment_site(t *testing.T) {
	res := LintFragment("sites", "shop", lintFixture(t, "frag_site.yaml"), LintOptions{})
	mismatch, ok := issueAt(res.Issues, "template.name_mismatch", "sites[0].sitename")
	require.True(t, ok, describe(res.Issues))
	assert.Equal(t, SeverityError, mismatch.Severity)
	assert.Equal(t, "other", mismatch.Received)

	xref, ok := issueAt(res.Issues, "xref.rpx", "sites[0].reverse_proxy_template")
	require.True(t, ok, describe(res.Issues))
	assert.Equal(t, SeverityWarning, xref.Severity)
	assert.Equal(t, 4, xref.Line, "lines are those of the fragment")

	// The same site in a whole document: the reference is an error there.
	whole := Lint([]byte("Caddyfile:\n  import_folders: [sites-enabled]\nsites:\n  - sitename: other\n    domains: shop.example\n    reverse_proxy_template: missing_rpx\n"), LintOptions{})
	xref, ok = issueAt(whole.Issues, "xref.rpx", "sites[0].reverse_proxy_template")
	require.True(t, ok)
	assert.Equal(t, SeverityError, xref.Severity)

	named := LintFragment("sites", "other", lintFixture(t, "frag_site.yaml"), LintOptions{})
	assert.Empty(t, issuesWithCode(named.Issues, "template.name_mismatch"))
	assert.False(t, named.HasErrors(), describe(named.Issues))
	require.NotNil(t, named.Doc)
	require.Len(t, named.Doc.Sites, 1)
	assert.Equal(t, "other", named.Doc.Sites[0].Sitename)
}

func TestLintFragment_outOfScope(t *testing.T) {
	res := LintFragment("headers", "web", lintFixture(t, "frag_headers_out_of_scope.yaml"), LintOptions{})
	iss, ok := issueAt(res.Issues, "scope.out_of_scope", "helpers.headers.web.sites")
	require.True(t, ok, describe(res.Issues))
	assert.Equal(t, SeverityError, iss.Severity)
	assert.Equal(t, "sites", iss.Received)

	// A key the section owns is in scope even when it is also a section name.
	honeypot := LintFragment("honeypot", "", []byte("mode: observe\nsites: all\n"), LintOptions{})
	assert.Empty(t, honeypot.Issues, describe(honeypot.Issues))
	site := LintFragment("sites", "shop", []byte("sitename: shop\ndomains: shop.example\nhoneypot:\n  ua_header: X-UA\n"), LintOptions{})
	assert.Empty(t, issuesWithCode(site.Issues, "scope.out_of_scope"))
}

func TestLintFragment_everySection(t *testing.T) {
	valid := map[string]string{
		"paths":         "root: /etc/caddy\nwww: www\n",
		"coraza":        "crs_enabled: true\nrotation:\n  keep: 3\n",
		"fingerprints":  "ja4h: true\n",
		"honeypot":      "mode: block\ntrigger_path: /trap\n",
		"caddyfile":     "import_folders:\n  - sites-enabled\nencode: gzip\n",
		"headers":       "set:\n  - \"Server: nginx\"\ndefer: true\n",
		"filters":       "type: blacklist\nkind: ua\nlist:\n  - curl\n",
		"matchers":      "- path: /api/*\n- method: GET\n",
		"reverse_proxy": "uri: http://app:8080\n",
		"sites":         "sitename: web\ndomains:\n  - shop.example\n",
	}
	for _, id := range SectionIDs() {
		text, ok := valid[id]
		if id == "document" {
			require.False(t, ok)
			continue
		}
		require.True(t, ok, "no fragment for section %s", id)
		res := LintFragment(id, "web", []byte(text), LintOptions{})
		assert.Empty(t, res.Issues, "%s:%s", id, describe(res.Issues))
		assert.NotNil(t, res.Doc, id)
		assert.NotNil(t, res.Root, id)
		assert.Equal(t, text, string(res.Sanitized), id)
	}

	// The object form of a matcher.
	res := LintFragment("matchers", "api_matcher", []byte("name: api\nclauses:\n  - path: /api/*\n"), LintOptions{})
	assert.Empty(t, res.Issues, describe(res.Issues))
	assert.Equal(t, []MatcherIdentity{{Key: "api_matcher", AtName: "api"}}, MatcherIdentities(res.Doc))

	for _, id := range []string{"document", "nope", ""} {
		res := LintFragment(id, "web", []byte("force_rebuild: true\n"), LintOptions{})
		require.Len(t, res.Issues, 1, id)
		assert.Equal(t, "scope.out_of_scope", res.Issues[0].Code, id)
		assert.True(t, res.HasErrors(), id)
		assert.Nil(t, res.Doc, id)
	}
}

func TestLintFragment_keepsOnlyItsOwnIssues(t *testing.T) {
	// In a whole document these trusted proxies clash with the default honeypot
	// ip_source; that issue sits outside the Caddyfile fragment.
	text := "import_folders:\n  - sites-enabled\ntrusted_proxies:\n  ranges:\n    - 10.0.0.0/8\nbanner: hello\n"
	res := LintFragment("caddyfile", "", []byte(text), LintOptions{})
	require.Len(t, res.Issues, 1, describe(res.Issues))
	assert.Equal(t, "caddyfile.unknown_key", res.Issues[0].Code)
	assert.Equal(t, "Caddyfile.banner", res.Issues[0].Path)
	assert.Equal(t, 6, res.Issues[0].Line)

	// Checks against other sections cannot be decided in a fragment.
	honeypot := LintFragment("honeypot", "", []byte("sites:\n  - shop\nip_source: client_ip\n"), LintOptions{})
	for _, code := range []string{"honeypot.sites_unknown", "honeypot.client_ip_requires_trusted_proxies"} {
		got := issuesWithCode(honeypot.Issues, code)
		require.Len(t, got, 1, "%s:%s", code, describe(honeypot.Issues))
		assert.Equal(t, SeverityWarning, got[0].Severity, code)
	}
	assert.False(t, honeypot.HasErrors())

	// A real error stays an error, at the line of the fragment.
	filter := LintFragment("filters", "bots", []byte("type: denylist\nkind: ua\nlist: [curl]\n"), LintOptions{})
	iss, ok := issueAt(filter.Issues, "filters.type", "helpers.filters.bots.type")
	require.True(t, ok, describe(filter.Issues))
	assert.Equal(t, SeverityError, iss.Severity)
	assert.Equal(t, 1, iss.Line)

	jail := LintFragment("paths", "", []byte("root: /srv/other\n"), LintOptions{JailBase: "/etc/caddy"})
	_, ok = issueAt(jail.Issues, "paths.root_jail", "paths.root")
	assert.True(t, ok, describe(jail.Issues))

	bad := LintFragment("headers", "web", []byte("set: [\n"), LintOptions{})
	require.Len(t, bad.Issues, 1, describe(bad.Issues))
	assert.Equal(t, "yaml.parse", bad.Issues[0].Code)
	assert.Nil(t, bad.Doc)

	dup := LintFragment("headers", "web", []byte("set:\n  - \"A: b\"\nset:\n  - \"C: d\"\n"), LintOptions{DocChecks: DocChecksWarn})
	iss, ok = issueAt(dup.Issues, "yaml.duplicate_key", "helpers.headers.web.set")
	require.True(t, ok, describe(dup.Issues))
	assert.Equal(t, SeverityWarning, iss.Severity)
	assert.Equal(t, 3, iss.Line)
}

// decodeMapping repeats the body of Decode for a document that exists as
// nodes. This binds the two: a key added to Decode alone makes them differ.
func TestDecodeMappingMatchesDecode(t *testing.T) {
	var inputs [][]byte
	edge, err := os.ReadFile(edgeFixture)
	require.NoError(t, err)
	inputs = append(inputs, edge)
	files, err := filepath.Glob(filepath.Join("testdata", "lint", "*.yaml"))
	require.NoError(t, err)
	for _, file := range append(files, filepath.Join("testdata", "valid_minimal.yaml")) {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		inputs = append(inputs, data)
	}
	for key := range rootKeys {
		inputs = append(inputs, []byte(key+": wrong-kind\n"), []byte(key+": {}\n"), []byte(key+": []\n"), []byte(key+":\n"))
	}
	inputs = append(inputs, []byte("unknown: 1\n"), []byte("{}\n"))

	compared := 0
	for _, data := range inputs {
		var root yaml.Node
		if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
			continue
		}
		wantDoc, wantIssues := Decode(data)
		gotDoc, gotIssues := decodeMapping(root.Content[0])
		require.Equal(t, wantDoc, gotDoc, string(data))
		require.Equal(t, wantIssues, gotIssues, string(data))
		compared++
	}
	assert.Greater(t, compared, 4*len(rootKeys))
}
