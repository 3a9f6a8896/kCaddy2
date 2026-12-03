package caddyconfig

import (
	_ "embed"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata/catalog_keys.golden")

// decodeSource is the decoder source the test binary was built from; the
// switch test reads the case labels out of it.
//
//go:embed decode.go
var decodeSource string

// decoderKeySets maps each catalogue object id to the key set its decoder accepts.
var decoderKeySets = map[string]map[string]bool{
	"root":                                rootKeys,
	"helpers":                             helpersKeys,
	"paths":                               pathsKeys,
	"coraza":                              corazaAllowedKeys,
	"coraza.rotation":                     corazaRotationAllowed,
	"fingerprints":                        fingerprintsAllowedKeys,
	"honeypot":                            honeypotAllowedKeys,
	"sites.honeypot":                      siteHoneypotAllowedKeys,
	"caddyfile":                           caddyfileKeys,
	"caddyfile.trusted_proxies":           trustedProxiesAllowedKeys,
	"headers.profile":                     headerProfileKeys,
	"filters.profile":                     filterProfileKeys,
	"matchers.profile":                    matcherProfileKeys,
	"matchers.clause":                     matcherClauseKeys,
	"reverse_proxy.profile":               reverseProxyProfileKeys,
	"reverse_proxy.transport":             reverseProxyTransportKeys,
	"reverse_proxy.header_set_strip":      headerSetStripKeys,
	"reverse_proxy.handle_response":       handleResponseKeys,
	"reverse_proxy.handle_response.error": handleResponseErrorKeys,
	"sites.site":                          siteKeys,
	"handle":                              handleKeys,
	"root_block":                          rootBlockKeys,
	"rewrite":                             rewriteKeys,
	"http":                                httpKeys,
	"respond":                             respondKeys,
	"log":                                 logKeys,
	"error":                               errorKeys,
}

func objectIDs() []string {
	ids := make([]string, 0, len(decoderKeySets))
	for id := range decoderKeySets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func TestCatalogKeysMatchDecoders(t *testing.T) {
	require.Len(t, decoderKeySets, 27)
	for _, id := range objectIDs() {
		t.Run(id, func(t *testing.T) {
			want, got := decoderKeySets[id], ObjectKeys(id)
			require.NotEmpty(t, want)
			for k := range want {
				assert.True(t, got[k], "decoder accepts %q, the catalogue lacks it", k)
			}
			for k := range got {
				assert.True(t, want[k], "the catalogue lists %q, the decoder rejects it", k)
			}
		})
	}

	coraza := ObjectKeys("coraza")
	require.NotEmpty(t, coraza)
	for k := range coraza {
		assert.False(t, corazaForbiddenKeys[strings.ToLower(k)], "forbidden coraza key %q is in the catalogue", k)
	}
	assert.Nil(t, ObjectKeys("nope"))
}

func TestRootAndHelpersKeysMatchSwitch(t *testing.T) {
	// A document holding every listed key, plus one extra key where asked.
	doc := func(extraRoot, extraHelpers string) []byte {
		helpers := map[string]any{}
		for k := range helpersKeys {
			helpers[k] = map[string]any{}
		}
		if extraHelpers != "" {
			helpers[extraHelpers] = map[string]any{}
		}
		root := map[string]any{}
		for k := range rootKeys {
			root[k] = map[string]any{}
		}
		root["helpers"] = helpers
		if extraRoot != "" {
			root[extraRoot] = map[string]any{}
		}
		data, err := yaml.Marshal(root)
		require.NoError(t, err)
		return data
	}
	unknown := func(data []byte) []string {
		_, issues := Decode(data)
		var out []string
		for _, iss := range issues {
			if iss.Code == "root.unknown_key" || iss.Code == "helpers.unknown_key" {
				out = append(out, iss.Code+" "+iss.Path)
			}
		}
		return out
	}

	require.True(t, rootKeys["helpers"])
	assert.Empty(t, unknown(doc("", "")))
	assert.Equal(t, []string{"root.unknown_key __extra__"}, unknown(doc("__extra__", "")))
	assert.Equal(t, []string{"helpers.unknown_key helpers.__extra__"}, unknown(doc("", "__extra__")))

	// The other direction: every case of the two switches is listed.
	assert.Equal(t, rootKeys, switchLabels(t, "Decode", "keyNode"))
	assert.Equal(t, helpersKeys, switchLabels(t, "decodeHelpers", "k"))
}

// switchLabels returns the string case labels of the switch on <ident>.Value
// in the named function of decode.go.
func switchLabels(t *testing.T, fn, ident string) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "decode.go", decodeSource, 0)
	require.NoError(t, err)
	labels := map[string]bool{}
	switches := 0
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || fd.Name.Name != fn {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			sel, ok := sw.Tag.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Value" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != ident {
				return true
			}
			switches++
			for _, stmt := range sw.Body.List {
				for _, label := range stmt.(*ast.CaseClause).List {
					lit, ok := label.(*ast.BasicLit)
					require.True(t, ok && lit.Kind == token.STRING, "%s: a case label is not a string literal", fn)
					s, err := strconv.Unquote(lit.Value)
					require.NoError(t, err)
					labels[s] = true
				}
			}
			return false
		})
	}
	require.Equal(t, 1, switches, "%s: want exactly one switch on %s.Value", fn, ident)
	return labels
}

func TestCatalogGolden(t *testing.T) {
	var lines []string
	for _, id := range objectIDs() {
		for k := range ObjectKeys(id) {
			lines = append(lines, id+": "+k)
		}
	}
	require.NotEmpty(t, lines)
	sort.Strings(lines)
	got := strings.Join(lines, "\n") + "\n"

	path := filepath.Join("testdata", "catalog_keys.golden")
	if *updateGolden {
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "create it with: go test -run TestCatalogGolden -update")
	assert.Equal(t, string(want), got, "catalogue keys changed; review, then rerun with -update")
}

func TestCatalogSections(t *testing.T) {
	// NamePattern only where the decoder enforces it (matchers.go, reverse_proxy.go).
	const name = `^[A-Za-z_][A-Za-z0-9_]*$`
	want := []Section{
		{ID: "document", YAMLPath: "", Kind: KindSingleton, Group: "global_settings"},
		{ID: "paths", YAMLPath: "paths", Kind: KindSingleton, Templatable: true, Group: "global_settings"},
		{ID: "coraza", YAMLPath: "coraza", Kind: KindSingleton, Templatable: true, Group: "global_settings"},
		{ID: "fingerprints", YAMLPath: "fingerprints", Kind: KindSingleton, Templatable: true, Group: "global_settings"},
		{ID: "honeypot", YAMLPath: "honeypot", Kind: KindSingleton, Templatable: true, Group: "global_settings"},
		{ID: "caddyfile", YAMLPath: "Caddyfile", Kind: KindSingleton, Templatable: true, Group: "main_site"},
		{ID: "headers", YAMLPath: "helpers.headers", Kind: KindMap, Templatable: true, Group: "response_headers"},
		{ID: "filters", YAMLPath: "helpers.filters", Kind: KindMap, Templatable: true, Group: "filters"},
		{ID: "matchers", YAMLPath: "helpers.matchers", Kind: KindMap, NamePattern: name, Templatable: true, Group: "matchers"},
		{ID: "reverse_proxy", YAMLPath: "helpers.reverse_proxy", Kind: KindMap, NamePattern: name, Templatable: true, Group: "reverse_proxy"},
		{ID: "sites", YAMLPath: "sites", Kind: KindList, KeyField: "sitename", Templatable: true, Group: "site"},
	}
	got := Catalog()
	require.Len(t, got, 11)

	var ids []string
	for i, w := range want {
		g := got[i]
		assert.NotEmpty(t, g.Label, w.ID)
		assert.NotEmpty(t, g.Fields, w.ID)
		g.Label, g.Fields = "", nil
		assert.Equal(t, w, g)

		sec, ok := SectionByID(w.ID)
		require.True(t, ok, w.ID)
		assert.Equal(t, got[i], sec)
		ids = append(ids, w.ID)
	}
	assert.Equal(t, ids, SectionIDs())

	_, ok := SectionByID("nope")
	assert.False(t, ok)

	doc, _ := SectionByID("document")
	require.Len(t, doc.Fields, 1)
	assert.Equal(t, "force_rebuild", doc.Fields[0].Key)
}

// catalogField returns the field reached from a section by following keys; a
// key may name a nested field or a one_of variant.
func catalogField(t *testing.T, section string, keys ...string) Field {
	t.Helper()
	sec, ok := SectionByID(section)
	require.True(t, ok, section)
	fs := sec.Fields
	var f Field
	for _, k := range keys {
		i := slices.IndexFunc(fs, func(c Field) bool { return c.Key == k })
		require.GreaterOrEqual(t, i, 0, "%s %v: no field %q", section, keys, k)
		f = fs[i]
		fs = append(slices.Clone(f.Fields), f.Variants...)
	}
	return f
}

func TestCatalogFieldRules(t *testing.T) {
	types := map[FieldType]bool{
		FieldString: true, FieldText: true, FieldBool: true, FieldInt: true, FieldEnum: true,
		FieldStringList: true, FieldRef: true, FieldRefList: true, FieldObject: true,
		FieldObjectList: true, FieldOneOf: true, FieldClauses: true, FieldAny: true,
	}
	sections := map[string]bool{}
	for _, id := range SectionIDs() {
		sections[id] = true
	}
	var check func(path string, fs []Field)
	check = func(path string, fs []Field) {
		seen := map[string]bool{}
		for _, f := range fs {
			p := path + "." + f.Key
			assert.NotEmpty(t, f.Key, path)
			assert.False(t, seen[f.Key], "%s: duplicate key", p)
			seen[f.Key] = true
			assert.True(t, types[f.Type], "%s: unknown type %q", p, f.Type)
			if f.Type == FieldRef || f.Type == FieldRefList {
				assert.True(t, sections[f.RefTarget], "%s: ref target %q is not a section", p, f.RefTarget)
			} else {
				assert.Empty(t, f.RefTarget, p)
			}
			if f.Type == FieldEnum {
				assert.NotEmpty(t, f.Enum, p)
			}
			if f.Type == FieldOneOf {
				assert.GreaterOrEqual(t, len(f.Variants), 2, p)
			} else {
				assert.Empty(t, f.Variants, p)
			}
			for _, re := range []string{f.Pattern, f.AdvisoryPattern} {
				_, err := regexp.Compile(re)
				assert.NoError(t, err, p)
			}
			check(p, f.Fields)
			check(p+"|", f.Variants)
		}
	}
	for _, s := range Catalog() {
		_, err := regexp.Compile(s.NamePattern)
		assert.NoError(t, err, s.ID)
		check(s.ID, s.Fields)
	}

	t.Run("references", func(t *testing.T) {
		for _, tc := range []struct {
			section string
			keys    []string
			typ     FieldType
			target  string
		}{
			{"caddyfile", []string{"headers_template"}, FieldRef, "headers"},
			{"caddyfile", []string{"filters_templates"}, FieldRefList, "filters"},
			{"caddyfile", []string{"reverse_proxy_template"}, FieldRef, "reverse_proxy"},
			{"caddyfile", []string{"matchers_templates", "list"}, FieldRefList, "matchers"},
			{"caddyfile", []string{"handle", "headers_template"}, FieldRef, "headers"},
			{"caddyfile", []string{"handle", "reverse_proxy_template"}, FieldRef, "reverse_proxy"},
			{"caddyfile", []string{"handle", "matchers_templates", "list"}, FieldRefList, "matchers"},
			{"sites", []string{"headers_template"}, FieldRef, "headers"},
			{"sites", []string{"filters_templates"}, FieldRefList, "filters"},
			{"sites", []string{"reverse_proxy_template"}, FieldRef, "reverse_proxy"},
			{"sites", []string{"matchers_templates", "list"}, FieldRefList, "matchers"},
			{"sites", []string{"handle", "headers_template"}, FieldRef, "headers"},
			{"sites", []string{"handle", "reverse_proxy_template"}, FieldRef, "reverse_proxy"},
			{"sites", []string{"handle", "matchers_templates", "list"}, FieldRefList, "matchers"},
			{"reverse_proxy", []string{"matchers_templates", "list"}, FieldRefList, "matchers"},
			{"honeypot", []string{"sites", "list"}, FieldRefList, "sites"},
		} {
			f := catalogField(t, tc.section, tc.keys...)
			assert.Equal(t, tc.typ, f.Type, "%s %v", tc.section, tc.keys)
			assert.Equal(t, tc.target, f.RefTarget, "%s %v", tc.section, tc.keys)
		}
	})

	t.Run("one_of", func(t *testing.T) {
		for _, tc := range []struct {
			section string
			keys    []string
		}{
			{"sites", []string{"domains"}},
			{"sites", []string{"tls"}},
			{"sites", []string{"matchers_templates"}},
			{"sites", []string{"error"}},
			{"sites", []string{"handle", "matcher"}},
			{"caddyfile", []string{"tls"}},
			{"filters", []string{"source"}},
			{"honeypot", []string{"sites"}},
			{"reverse_proxy", []string{"handle_response"}},
		} {
			assert.Equal(t, FieldOneOf, catalogField(t, tc.section, tc.keys...).Type, "%s %v", tc.section, tc.keys)
		}
	})

	t.Run("exclusive group", func(t *testing.T) {
		group := catalogField(t, "caddyfile", "reverse_proxy_template").ExclusiveGroup
		assert.NotEmpty(t, group)
		assert.Equal(t, group, catalogField(t, "caddyfile", "default_page").ExclusiveGroup)
		assert.Equal(t, group, catalogField(t, "caddyfile", "respond").ExclusiveGroup)
	})

	t.Run("advisory patterns", func(t *testing.T) {
		for _, tc := range []struct {
			section string
			keys    []string
			pattern string
		}{
			{"reverse_proxy", []string{"uri"}, `^https?://\S+$`},
			{"sites", []string{"group"}, `^[A-Za-z0-9_-]*$`},
			{"caddyfile", []string{"import_folders"}, `^[a-zA-Z0-9_.-]+(\/\*)?$`},
			{"headers", []string{"strip"}, `^[A-Za-z0-9*-]+$`},
			{"reverse_proxy", []string{"header_up", "strip"}, `^[A-Za-z0-9*-]+$`},
			{"reverse_proxy", []string{"header_down", "strip"}, `^[A-Za-z0-9*-]+$`},
		} {
			f := catalogField(t, tc.section, tc.keys...)
			assert.Equal(t, tc.pattern, f.AdvisoryPattern, "%s %v", tc.section, tc.keys)
			assert.Empty(t, f.Pattern, "%s %v: an advisory rule must not be enforced", tc.section, tc.keys)
		}
	})

	t.Run("max len", func(t *testing.T) {
		assert.Equal(t, 2048, catalogField(t, "reverse_proxy", "uri").MaxLen)
		assert.Equal(t, 64, catalogField(t, "sites", "sitename").MaxLen)
		assert.Equal(t, 64, catalogField(t, "sites", "group").MaxLen)
		assert.Equal(t, 64, catalogField(t, "matchers", "name").MaxLen)
		assert.Equal(t, FieldText, catalogField(t, "sites", "custom_config").Type)
		assert.Equal(t, 8192, catalogField(t, "sites", "custom_config").MaxLen)
	})

	t.Run("header set pattern mirrors isHeaderKV", func(t *testing.T) {
		pattern := catalogField(t, "headers", "set").Pattern
		assert.Equal(t, pattern, catalogField(t, "reverse_proxy", "header_up", "set").Pattern)
		assert.Equal(t, pattern, catalogField(t, "reverse_proxy", "header_down", "set").Pattern)
		re := regexp.MustCompile(pattern)
		for _, s := range []string{
			"", "Server", "Server:nginx", "Server :nginx", "Server:\tnginx",
			"Server: nginx", "Server : nginx", ": ", "X: ", ": v",
			"first\nServer: nginx", "Server: nginx\nlast", "first\nServer:nginx",
		} {
			assert.Equal(t, isHeaderKV(s), re.MatchString(s), "%q", s)
		}
	})

	t.Run("clauses", func(t *testing.T) {
		clauses := catalogField(t, "matchers", "clauses")
		assert.Equal(t, FieldClauses, clauses.Type)
		assert.Len(t, clauses.Fields, 16)
		assert.Equal(t, []string{"http", "https", "grpc"}, catalogField(t, "matchers", "clauses", "protocol").Enum)
		assert.Equal(t, FieldClauses, catalogField(t, "matchers", "clauses", "not").Type)
		assert.Equal(t, FieldStringList, catalogField(t, "matchers", "clauses", "file", "try_files").Type)
	})
}

// --- conformance: every enforced rule in the catalogue is enforced by the decoders ---

// One_of values in the fixture: entry 0 puts every one_of in its first variant,
// entry 1 in its second.
var conformanceVariants = []map[string]string{
	{
		"<<domains>>":            `example.com`,
		"<<tls>>":                `internal`,
		"<<matchers_templates>>": `"*"`,
		"<<source>>":             `remote_ip`,
		"<<honeypot_sites>>":     `all`,
		"<<error>>":              `{status: 404, message: gone}`,
		"<<handle_response>>":    `{matcher: "@p_at", error: {status: 502, message: bad}}`,
		"<<handle_matcher>>":     `"/h/*"`,
	},
	{
		"<<domains>>":            `[example.com]`,
		"<<tls>>":                `false`,
		"<<matchers_templates>>": `[p]`,
		"<<source>>":             `[remote_ip]`,
		"<<honeypot_sites>>":     `[p]`,
		"<<error>>":              `[{status: 404, message: gone}]`,
		"<<handle_response>>":    `[{matcher: "@p_at", error: {status: 502, message: bad}}]`,
		"<<handle_matcher>>":     `404`,
	},
}

const (
	conformanceRoot   = `{path: /srv/www, file_server: true, rewrites: [{matcher: /a, rewrite_to: /b}], error: <<error>>}`
	conformanceHandle = `{mode: path, matcher: <<handle_matcher>>, root: ` + conformanceRoot + `, reverse_proxy_template: p, ` +
		`rewrites: [{matcher: /a, rewrite_to: /b}], respond: {body: ok, code: 200}, ` +
		`matchers_templates: <<matchers_templates>>, headers_template: p, error: <<error>>}`
)

// conformanceYAML is a valid document that sets every constrained catalogue
// field in every place it can appear. Map sections hold one entry, "p". The
// matcher clauses follow catalogue order, one clause per key.
const conformanceYAML = `
force_rebuild: false
paths: {root: /etc/caddy, config_dir: config, www: www, log: log, storage: storage, assets: assets}
coraza:
  crs_enabled: true
  request_body_access: true
  audit_log_parts: ABCFHZ
  rotation: {max_size_mb: 100, keep: 7, retain_days: 14, dir_mode: "0750"}
fingerprints: {ja4h: true}
honeypot:
  mode: block
  trigger_path: /trap
  sites: <<honeypot_sites>>
  ip_source: client_ip
  ua_header: User-Agent
  retain_days: 30
helpers:
  headers:
    p: {set: ["Server: nginx"], strip: [X-Powered-By], defer: true}
  filters:
    p: {type: blacklist, kind: ip, list: [10.0.0.0/8], source: <<source>>}
  matchers:
    p:
      name: p_at
      clauses:
        - host: example.com
        - path: /api/*
        - path_regexp: {re: ^/x}
        - query: a=1
        - method: GET
        - header: {X-A: b}
        - header_regexp: {re: [X-A, ^b]}
        - protocol: https
        - remote_ip: 10.0.0.0/8
        - client_ip: 10.0.0.0/8
        - status: "404"
        - file: {try_files: ["{path}"]}
        - not: [{host: other.example.com}]
        - expression: "{method} == 'GET'"
        - vars: {a: b}
        - vars_regexp: {a: ^b}
  reverse_proxy:
    p:
      matcher: "@p_at"
      uri: http://127.0.0.1:8080
      transport: {mode: http, tls_insecure_skip_verify: false, tls_server_name: example.com}
      header_up: {set: ["X-A: b"], strip: [X-B]}
      header_down: {set: ["X-A: b"], strip: [X-B]}
      matchers_templates: <<matchers_templates>>
      handle_response: <<handle_response>>
Caddyfile:
  import_folders: [sites-enabled]
  filters_templates: [p]
  matchers_templates: <<matchers_templates>>
  headers_template: p
  http: {http: true, https: true, http_port: 80, https_port: 443}
  respond: {body: ok, code: 200}
  tls: <<tls>>
  rewrites: [{matcher: /a, rewrite_to: /b}]
  error: <<error>>
  handle: [` + conformanceHandle + `]
  trusted_proxies: {ranges: [10.0.0.0/8], headers: [X-Forwarded-For], strict: true}
sites:
  - domains: <<domains>>
    sitename: p
    group: g1
    enable: true
    http: {http: true, https: true, http_port: 8080, https_port: 8443}
    respond: {body: ok, code: 200}
    root: ` + conformanceRoot + `
    reverse_proxy_template: p
    handle: [` + conformanceHandle + `]
    headers_template: p
    filters_templates: [p]
    matchers_templates: <<matchers_templates>>
    tls: <<tls>>
    rewrites: [{matcher: /a, rewrite_to: /b}]
    error: <<error>>
    ja4_upstream_header: X-Edge-JA4
    honeypot: {ua_header: X-UA}
`

// patternViolations gives one value that breaks each enforced Pattern.
var patternViolations = map[string]string{
	`^[A-Za-z_][A-Za-z0-9_]*$`: "9 bad-name",
	`: `:                       "NoColonSpace",
}

// confLoc is a place in a YAML document: mapping keys (string) and list indexes (int).
type confLoc []any

func (l confLoc) add(steps ...any) confLoc {
	return append(l[:len(l):len(l)], steps...)
}

// String renders the place the way the decoders write issue paths.
func (l confLoc) String() string {
	var b strings.Builder
	for _, step := range l {
		switch s := step.(type) {
		case string:
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(s)
		case int:
			fmt.Fprintf(&b, "[%d]", s)
		}
	}
	return b.String()
}

func confGet(doc any, loc confLoc) (any, bool) {
	cur := doc
	for _, step := range loc {
		switch s := step.(type) {
		case string:
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, false
			}
			if cur, ok = m[s]; !ok {
				return nil, false
			}
		case int:
			l, ok := cur.([]any)
			if !ok || s >= len(l) {
				return nil, false
			}
			cur = l[s]
		}
	}
	return cur, true
}

// confSet writes val at loc, or removes the key when omit is set.
func confSet(t *testing.T, doc any, loc confLoc, val any, omit bool) {
	t.Helper()
	parent, ok := confGet(doc, loc[:len(loc)-1])
	require.True(t, ok, "no parent for %s", loc)
	switch s := loc[len(loc)-1].(type) {
	case string:
		m := parent.(map[string]any)
		if omit {
			delete(m, s)
		} else {
			m[s] = val
		}
	case int:
		require.False(t, omit, "cannot omit list item %s", loc)
		parent.([]any)[s] = val
	}
}

func conformanceDoc(t *testing.T, variant int) map[string]any {
	t.Helper()
	var pairs []string
	for k, v := range conformanceVariants[variant] {
		pairs = append(pairs, k, v)
	}
	text := strings.NewReplacer(pairs...).Replace(conformanceYAML)
	require.NotContains(t, text, "<<")
	var doc map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(text), &doc))
	return doc
}

func conformanceIssues(t *testing.T, doc map[string]any) []Issue {
	t.Helper()
	data, err := yaml.Marshal(doc)
	require.NoError(t, err)
	_, issues := DecodeAndValidate(data)
	return issues
}

// confTarget is one catalogue field that carries an enforced rule, with its
// place in the fixture.
type confTarget struct {
	name  string // catalogue position, e.g. sites.handle.root.error|list.status
	field Field
	loc   confLoc
}

// confTargets walks the whole catalogue and returns every field with Enum,
// Min, Max, Pattern or Required, once per place it appears. One_of fields are
// followed into the given variant.
func confTargets(t *testing.T, variant int) []confTarget {
	t.Helper()
	var out []confTarget
	var walk func(name string, fs []Field, at confLoc)
	var visit func(name string, f Field, at confLoc)
	visit = func(name string, f Field, at confLoc) {
		if f.Required || f.Pattern != "" || len(f.Enum) > 0 || f.Min != nil || f.Max != nil {
			out = append(out, confTarget{name: name, field: f, loc: at})
		}
		switch f.Type {
		case FieldObject:
			walk(name, f.Fields, at)
		case FieldObjectList:
			walk(name, f.Fields, at.add(0))
		case FieldClauses:
			for i, c := range f.Fields {
				visit(name+"."+c.Key, c, at.add(i, c.Key))
			}
		case FieldOneOf:
			require.LessOrEqual(t, len(f.Variants), len(conformanceVariants), "%s: add a fixture variant", name)
			if variant < len(f.Variants) {
				v := f.Variants[variant]
				visit(name+"|"+v.Key, v, at)
			}
		}
	}
	walk = func(name string, fs []Field, at confLoc) {
		for _, f := range fs {
			visit(name+"."+f.Key, f, at.add(f.Key))
		}
	}
	for _, s := range Catalog() {
		at := yamlLoc(s.YAMLPath)
		switch s.Kind {
		case KindMap:
			at = at.add("p")
		case KindList:
			at = at.add(0)
		}
		walk(s.ID, s.Fields, at)
	}
	return out
}

// yamlLoc splits a dotted YAML path.
func yamlLoc(path string) confLoc {
	var at confLoc
	if path != "" {
		for _, k := range strings.Split(path, ".") {
			at = at.add(k)
		}
	}
	return at
}

// confCase is one value to try at a field. The decoders must reject it; for an
// accept case they must raise no error at the field.
type confCase struct {
	kind   string
	value  any
	omit   bool
	accept bool
}

// confCases derives the cases from the field's rules: each rule is tried just
// outside its bounds (rejected) and on them (accepted).
func confCases(t *testing.T, f Field) []confCase {
	t.Helper()
	var out []confCase
	if f.Required {
		out = append(out, confCase{kind: "omitted", omit: true})
	}
	if len(f.Enum) > 0 {
		out = append(out, confCase{kind: "enum", value: "__invalid__"})
		for _, member := range f.Enum {
			var value any = member
			if f.Type == FieldBool {
				b, err := strconv.ParseBool(member)
				require.NoError(t, err)
				value = b
			}
			out = append(out, confCase{kind: "accept=" + member, value: value, accept: true})
		}
	}
	if f.Min != nil {
		out = append(out,
			confCase{kind: "min", value: *f.Min - 1},
			confCase{kind: "accept=min", value: *f.Min, accept: true})
	}
	if f.Max != nil {
		out = append(out,
			confCase{kind: "max", value: *f.Max + 1},
			confCase{kind: "accept=max", value: *f.Max, accept: true})
	}
	if f.Pattern != "" {
		bad, ok := patternViolations[f.Pattern]
		require.True(t, ok, "no violating sample for pattern %q", f.Pattern)
		require.NotRegexp(t, f.Pattern, bad)
		out = append(out, confCase{kind: "pattern", value: bad})
	}
	return out
}

// acceptSetup adapts the fixture where a legal value depends on another field.
// Keys are "<field>/<case kind>".
var acceptSetup = map[string]func(t *testing.T, doc map[string]any){
	// validateHoneypot: remote_ip cannot be set together with Caddyfile.trusted_proxies.
	"honeypot.ip_source/accept=remote_ip": func(t *testing.T, doc map[string]any) {
		confSet(t, doc, confLoc{"Caddyfile", "trusted_proxies"}, nil, true)
	},
}

// enumLiterals pins every Enum in the catalogue. The accept cases prove each
// member is legal; this list shows when a legal member goes missing.
var enumLiterals = map[string][]string{
	"filters.type":                 {"blacklist", "whitelist"},
	"filters.kind":                 {"ip", "ua"},
	"filters.source|string":        {"remote_ip", "client_ip"},
	"filters.source|list":          {"remote_ip", "client_ip"},
	"honeypot.mode":                {"block", "observe"},
	"honeypot.ip_source":           {"remote_ip", "client_ip"},
	"honeypot.sites|all":           {"all"},
	"matchers.clauses.protocol":    {"http", "https", "grpc"},
	"reverse_proxy.transport.mode": {"http"},
	"caddyfile.handle.mode":        {"none", "path", "errors"},
	"sites.handle.mode":            {"none", "path", "errors"},
	"caddyfile.tls|internal":       {"internal"},
	"caddyfile.tls|disabled":       {"false"},
	"sites.tls|internal":           {"internal"},
	"sites.tls|disabled":           {"false"},
}

// errorsAt returns the error issues at path or below it.
func errorsAt(issues []Issue, path string) []Issue {
	var out []Issue
	for _, iss := range issues {
		at := iss.Path == path || strings.HasPrefix(iss.Path, path+".") || strings.HasPrefix(iss.Path, path+"[")
		if at && iss.Severity == SeverityError {
			out = append(out, iss)
		}
	}
	return out
}

func TestCatalogConformance(t *testing.T) {
	covered := map[string]bool{}
	for variant := range conformanceVariants {
		base := conformanceDoc(t, variant)
		require.Empty(t, conformanceIssues(t, base), "fixture variant %d must be valid", variant)

		targets := confTargets(t, variant)
		require.NotEmpty(t, targets)
		for _, tg := range targets {
			covered[tg.name] = true
			// Enum, Min, Max and Pattern of a string list apply to its items.
			valueAt := tg.loc
			if tg.field.Type == FieldStringList {
				valueAt = tg.loc.add(0)
			}
			good, ok := confGet(base, valueAt)
			require.True(t, ok, "%s: fixture variant %d has no value at %s", tg.name, variant, valueAt)
			if len(tg.field.Enum) > 0 {
				assert.Contains(t, tg.field.Enum, fmt.Sprint(good), tg.name)
				if want, ok := enumLiterals[tg.name]; assert.True(t, ok, "add %s to enumLiterals", tg.name) {
					assert.Equal(t, want, tg.field.Enum, tg.name)
				}
			}
			if tg.field.Min != nil {
				assert.GreaterOrEqual(t, good, *tg.field.Min, tg.name)
			}
			if tg.field.Max != nil {
				assert.LessOrEqual(t, good, *tg.field.Max, tg.name)
			}
			if tg.field.Pattern != "" {
				assert.Regexp(t, tg.field.Pattern, good, tg.name)
			}

			for _, c := range confCases(t, tg.field) {
				t.Run(fmt.Sprintf("%s/%s/variant%d", tg.name, c.kind, variant), func(t *testing.T) {
					doc := conformanceDoc(t, variant)
					if setup := acceptSetup[tg.name+"/"+c.kind]; setup != nil {
						setup(t, doc)
					}
					if c.omit {
						confSet(t, doc, tg.loc, nil, true)
					} else {
						confSet(t, doc, valueAt, c.value, false)
					}
					errs := errorsAt(conformanceIssues(t, doc), tg.loc.String())
					if c.accept {
						assert.Empty(t, errs, "decoders reject %v at %s", c.value, tg.loc)
					} else {
						assert.NotEmpty(t, errs, "decoders accept %s %v at %s", c.kind, c.value, tg.loc)
					}
				})
			}
		}
	}

	for name := range enumLiterals {
		assert.True(t, covered[name], "enumLiterals: %s is not an enum in the catalogue", name)
	}
	// The rules named in the requirement must be among the proven ones.
	for _, name := range []string{
		"filters.type", "filters.kind", "filters.source|string", "filters.source|list",
		"sites.handle.mode", "caddyfile.handle.mode", "reverse_proxy.transport.mode",
		"honeypot.mode", "honeypot.ip_source", "matchers.clauses.protocol",
		"sites.http.http_port", "sites.http.https_port", "caddyfile.http.http_port",
		"sites.respond.code", "sites.error|object.status", "sites.error|list.status",
		"coraza.rotation.max_size_mb", "coraza.rotation.keep", "coraza.rotation.retain_days",
		"reverse_proxy.uri", "sites.sitename", "sites.root.path", "sites.rewrites.rewrite_to",
		"sites.tls|internal", "sites.tls|disabled",
	} {
		assert.True(t, covered[name], "no conformance case for %s", name)
	}
}

// TestCatalogConformanceNames binds NamePattern to the decoders: a name that
// is not an identifier is rejected exactly where a section carries a pattern.
func TestCatalogConformanceNames(t *testing.T) {
	const odd = "site-alpha.example.com"
	for _, s := range Catalog() {
		if s.Kind == KindSingleton {
			continue
		}
		t.Run(s.ID, func(t *testing.T) {
			if s.NamePattern != "" {
				require.Regexp(t, s.NamePattern, "p")
				require.NotRegexp(t, s.NamePattern, odd)
			}
			doc := conformanceDoc(t, 0)
			at := yamlLoc(s.YAMLPath)
			if s.Kind == KindMap {
				entries, ok := confGet(doc, at)
				require.True(t, ok, at)
				m := entries.(map[string]any)
				m[odd] = m["p"]
				delete(m, "p")
				at = at.add(odd)
			} else {
				at = at.add(0, s.KeyField)
				confSet(t, doc, at, odd, false)
			}
			errs := errorsAt(conformanceIssues(t, doc), at.String())
			if s.NamePattern != "" {
				assert.NotEmpty(t, errs, "decoders accept the name %q", odd)
			} else {
				assert.Empty(t, errs, "decoders reject the name %q", odd)
			}
		})
	}

	// Names with dots and hyphens are in use: such a document has no issue at all.
	t.Run("document", func(t *testing.T) {
		_, issues := DecodeAndValidate([]byte(`
helpers:
  headers:
    sec-headers: {set: ["Server: nginx"]}
  filters:
    block-bots: {type: blacklist, kind: ua, list: [curl]}
Caddyfile:
  import_folders: [sites-enabled]
sites:
  - domains: app.example.com
    sitename: app.example.com
    headers_template: sec-headers
    filters_templates: [block-bots]
  - domains: alpha.example.com
    sitename: site-alpha
`))
		assert.Empty(t, issues)
	})
}

// nestedObjectIDs names the object a nested field holds: by field key, or by
// "<parent object id>/<key>" where the same key holds another object.
var nestedObjectIDs = map[string]string{
	"rotation":        "coraza.rotation",
	"trusted_proxies": "caddyfile.trusted_proxies",
	"honeypot":        "sites.honeypot",
	"clauses":         "matchers.clause",
	"transport":       "reverse_proxy.transport",
	"header_up":       "reverse_proxy.header_set_strip",
	"header_down":     "reverse_proxy.header_set_strip",
	"handle_response": "reverse_proxy.handle_response",
	"handle":          "handle",
	"root":            "root_block",
	"rewrites":        "rewrite",
	"http":            "http",
	"respond":         "respond",
	"log":             "log",
	"error":           "error",

	"reverse_proxy.handle_response/error": "reverse_proxy.handle_response.error",
	// validateMatcherClause checks the file clause inline; it has no key set.
	"matchers.clause/file": "",
}

// sectionObjectIDs names the object formed by a section's own fields. The
// document section has none: its field is one of the root keys.
var sectionObjectIDs = map[string]string{
	"paths": "paths", "coraza": "coraza", "fingerprints": "fingerprints", "honeypot": "honeypot",
	"caddyfile": "caddyfile", "headers": "headers.profile", "filters": "filters.profile",
	"matchers": "matchers.profile", "reverse_proxy": "reverse_proxy.profile", "sites": "sites.site",
}

func fieldKeys(fields []Field) map[string]bool {
	out := map[string]bool{}
	for _, f := range fields {
		out[f.Key] = true
	}
	return out
}

// TestCatalogObjectPlacements checks the key set of every object in the
// catalogue tree, wherever it is placed: ObjectKeys reads one placement of a
// shared object (http, handle, error, ...), this covers all the others.
func TestCatalogObjectPlacements(t *testing.T) {
	placed := map[string]string{} // place in the catalogue -> object id
	var walk func(parent, at string, fields []Field)
	walk = func(parent, at string, fields []Field) {
		for _, f := range fields {
			for _, holder := range append([]Field{f}, f.Variants...) {
				if len(holder.Fields) == 0 {
					continue
				}
				place := at + "." + f.Key
				if holder.Key != f.Key {
					place += "|" + holder.Key
				}
				id, ok := nestedObjectIDs[parent+"/"+f.Key]
				if !ok {
					id, ok = nestedObjectIDs[f.Key]
				}
				if !assert.True(t, ok, "%s: nested object has no object id", place) || id == "" {
					continue
				}
				assert.Equal(t, ObjectKeys(id), fieldKeys(holder.Fields), "%s must hold the %s keys", place, id)
				placed[place] = id
				walk(id, place, holder.Fields)
			}
		}
	}
	for _, s := range Catalog() {
		id, ok := sectionObjectIDs[s.ID]
		if !ok {
			require.Equal(t, "document", s.ID)
			continue
		}
		assert.Equal(t, ObjectKeys(id), fieldKeys(s.Fields), "section %s must hold the %s keys", s.ID, id)
		placed[s.ID] = id
		walk(id, s.ID, s.Fields)
	}

	// Every object id is placed somewhere.
	ids := map[string]bool{"root": true, "helpers": true}
	for _, id := range placed {
		ids[id] = true
	}
	for _, id := range objectIDs() {
		assert.True(t, ids[id], "object %s is nowhere in the catalogue tree", id)
	}
	// The shared objects were checked outside the placement ObjectKeys reads.
	for place, id := range map[string]string{
		"caddyfile.http":                           "http",
		"caddyfile.respond":                        "respond",
		"caddyfile.log":                            "log",
		"caddyfile.rewrites":                       "rewrite",
		"caddyfile.error|object":                   "error",
		"caddyfile.error|list":                     "error",
		"caddyfile.handle":                         "handle",
		"caddyfile.handle.respond":                 "respond",
		"caddyfile.handle.rewrites":                "rewrite",
		"caddyfile.handle.error|object":            "error",
		"caddyfile.handle.root":                    "root_block",
		"caddyfile.handle.root.rewrites":           "rewrite",
		"caddyfile.handle.root.error|list":         "error",
		"sites.error|list":                         "error",
		"sites.root.rewrites":                      "rewrite",
		"sites.root.error|object":                  "error",
		"sites.handle.respond":                     "respond",
		"sites.handle.rewrites":                    "rewrite",
		"sites.handle.error|list":                  "error",
		"sites.handle.root":                        "root_block",
		"sites.handle.root.rewrites":               "rewrite",
		"sites.handle.root.error|object":           "error",
		"reverse_proxy.header_down":                "reverse_proxy.header_set_strip",
		"reverse_proxy.handle_response|list":       "reverse_proxy.handle_response",
		"reverse_proxy.handle_response|list.error": "reverse_proxy.handle_response.error",
	} {
		assert.Equal(t, id, placed[place], place)
	}
}
