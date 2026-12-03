package caddyconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// This file is the lint path of the management console: Decode, Validate and
// ValidateRootJail, unchanged, plus checks they do not make. The daemon's
// compile path and the legacy config routes call the decoder directly and see
// none of the checks added here.

// DocCheckMode is the severity of the checks an accepted file may fail:
// doc.multidoc, doc.anchors, yaml.tabs and yaml.duplicate_key. Decode reads
// such a file without complaint, so content already on disk must stay usable.
type DocCheckMode int

const (
	DocChecksError DocCheckMode = iota // create, import, save
	DocChecksWarn                      // content that already exists on disk (activate, adopt, list, get)
)

// LintOptions configures Lint and LintFragment.
type LintOptions struct {
	JailBase  string       // passed to ValidateRootJail; "" skips the jail
	MaxBytes  int          // 0 = 1 MiB
	DocChecks DocCheckMode // the zero value is DocChecksError
}

// LintResult is what Lint found. Line and column numbers refer to Sanitized.
type LintResult struct {
	Doc       *Document  // nil when the YAML cannot be decoded
	Root      *yaml.Node // document node, nil on parse failure
	Issues    []Issue    // de-duplicated, sorted by line then column
	Sanitized []byte     // input after Sanitize; nil when the input is over MaxBytes
}

// HasErrors reports whether any issue is an error.
func (r LintResult) HasErrors() bool {
	for _, iss := range r.Issues {
		if iss.Severity == SeverityError {
			return true
		}
	}
	return false
}

// lintMaxBytes is the default input limit, the one mgmt applies to kcaddy.yaml.
const lintMaxBytes = 1 << 20

// Lint checks a whole kcaddy.yaml: it sanitises the input, checks the text and
// the YAML nodes, runs Decode, Validate and ValidateRootJail, and adds
// advisory warnings. It reports every problem it finds, with one exception:
// an input over MaxBytes is reported as doc.oversize and not read further.
//
// Issues of Decode and Validate come out as they are, except that one without
// a position gets the line of the node its path names, and one reported twice
// for the same path with the same message is kept once.
func Lint(data []byte, opts LintOptions) LintResult {
	l := linter{opts: opts}
	return l.run(data, nil)
}

// LintFragment checks the YAML of one object of a section on its own: the
// value of helpers.<x>.<name>, one item of sites, or a singleton section.
// It places the value at that path in an otherwise empty document, runs the
// stages of Lint and keeps the issues under the path, with positions in the
// fragment. Checks against other sections cannot be decided there and become
// warnings: xref.*, honeypot.sites_unknown,
// honeypot.client_ip_requires_trusted_proxies and
// sites.honeypot_not_participating.
//
// name is the map key for a map section, and the expected sitename for sites;
// singleton sections ignore it. The document section is not a fragment.
func LintFragment(sectionID, name string, data []byte, opts LintOptions) LintResult {
	l := linter{opts: opts}
	sec, ok := SectionByID(sectionID)
	if !ok || sec.YAMLPath == "" {
		l.bag.Add(Issue{
			Path: "<root>", Code: "scope.out_of_scope",
			Message:  fmt.Sprintf("%q is not a section a fragment can hold", sectionID),
			Received: sectionID, ReceivedKind: "string",
		})
		return LintResult{Issues: l.bag.Items()}
	}
	frag := &fragment{sec: sec, name: name, path: sec.YAMLPath}
	switch sec.Kind {
	case KindMap:
		frag.path += "." + name
	case KindList:
		frag.path += "[0]"
	}
	return l.run(data, frag)
}

// Sanitize strips a UTF-8 BOM, converts CRLF and lone CR to LF, and removes
// control characters (U+0000-0008, 000B, 000C, 000E-001F, 007F) and zero-width
// characters (U+200B-200D, 2060, FEFF). changed reports whether bytes differ.
// Tabs, line feeds and bytes that are not UTF-8 pass through; nothing is
// normalised.
func Sanitize(data []byte) (out []byte, changed bool) {
	out = make([]byte, 0, len(data))
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		switch {
		case r == '\r':
			out = append(out, '\n')
			if i+1 < len(data) && data[i+1] == '\n' {
				size = 2
			}
			changed = true
		case isStripped(r):
			changed = true // the BOM is U+FEFF, stripped wherever it is
		default:
			out = append(out, data[i:i+size]...)
		}
		i += size
	}
	return out, changed
}

func isStripped(r rune) bool {
	switch {
	case r <= 0x08, r == 0x0B, r == 0x0C, r >= 0x0E && r <= 0x1F, r == 0x7F:
		return true
	case r >= 0x200B && r <= 0x200D, r == 0x2060, r == 0xFEFF:
		return true
	}
	return false
}

type linter struct {
	opts LintOptions
	bag  IssueBag
}

// fragment is the object LintFragment checks and where it sits in the
// document built around it.
type fragment struct {
	sec  Section
	name string
	path string // helpers.<x>.<name>, sites[0] or the singleton key
}

func (l *linter) run(data []byte, frag *fragment) LintResult {
	limit := l.opts.MaxBytes
	if limit <= 0 {
		limit = lintMaxBytes
	}
	if len(data) > limit {
		// The limit keeps large inputs away from the parser, so stop here.
		l.bag.Add(Issue{
			Path: "<root>", Code: "doc.oversize",
			Message:  fmt.Sprintf("input is larger than %d bytes", limit),
			Received: strconv.Itoa(len(data)), ReceivedKind: "int",
		})
		return LintResult{Issues: l.bag.Items()}
	}

	text, changed := Sanitize(data)
	res := LintResult{Sanitized: text}
	if changed {
		line, column := firstDifference(data, text)
		l.bag.Add(Issue{
			Path: "<root>", Code: "doc.control_chars", Severity: SeverityWarning,
			Message: "a byte order mark, CR line endings, control or zero-width characters were removed before parsing",
			Line:    line, Column: column,
		})
	}
	for _, pos := range tabIndents(text) {
		l.bag.Add(Issue{
			Path: "<root>", Code: "yaml.tabs", Severity: l.docSeverity(),
			Message: "tab in indentation; indent with spaces",
			Line:    pos.line, Column: pos.column,
		})
	}

	parsed, extra, err := parseStream(text)
	if extra != nil {
		extra.Severity = l.docSeverity()
		l.bag.Add(*extra)
	}
	if frag == nil {
		doc, issues := Decode(text)
		l.addAll(issues)
		res.Doc, res.Root = doc, parsed
	} else {
		res.Doc, res.Root = l.decodeFragment(frag, text, parsed, err)
	}

	if res.Root != nil {
		l.checkNodes(res.Root, "", map[int]bool{})
	}
	if res.Doc != nil {
		Validate(res.Doc, &l.bag)
		ValidateRootJail(res.Doc, l.opts.JailBase, &l.bag)
		l.advise(res.Doc, res.Root)
	}
	res.Issues = l.issues(res.Root, frag)
	return res
}

// docSeverity is the severity of the checks DocCheckMode governs.
func (l *linter) docSeverity() Severity {
	if l.opts.DocChecks == DocChecksWarn {
		return SeverityWarning
	}
	return SeverityError
}

func (l *linter) addAll(issues []Issue) {
	for _, iss := range issues {
		l.bag.Add(iss)
	}
}

func (l *linter) warn(code, path, message, received string, at *yaml.Node) {
	iss := Issue{Path: path, Code: code, Severity: SeverityWarning, Message: message, Received: received}
	if received != "" {
		iss.ReceivedKind = "string"
	}
	if at != nil {
		iss.Line, iss.Column = at.Line, at.Column
	}
	l.bag.Add(iss)
}

// --- text and stream checks ---

// firstDifference returns the line and column in b of the first place where
// it differs from a.
func firstDifference(a, b []byte) (line, column int) {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	for i > 0 && i < len(b) && !utf8.RuneStart(b[i]) {
		i--
	}
	head := b[:i]
	lineStart := bytes.LastIndexByte(head, '\n') + 1
	return 1 + bytes.Count(head, []byte("\n")), 1 + utf8.RuneCount(head[lineStart:])
}

// parseStream parses the first YAML document of text and looks at what
// follows it. root is nil when text holds no document (err is io.EOF) or does
// not parse. extra is the doc.multidoc issue, nil when nothing follows:
// yaml.Unmarshal, and so Decode, reads one document and ignores the rest of
// the input even when that rest is not YAML.
func parseStream(text []byte) (root *yaml.Node, extra *Issue, err error) {
	dec := yaml.NewDecoder(bytes.NewReader(text))
	var first yaml.Node
	if err := dec.Decode(&first); err != nil {
		return nil, nil, err
	}
	var second yaml.Node
	switch err := dec.Decode(&second); {
	case err == nil:
		extra = &Issue{
			Message: "more than one YAML document; only the first is read",
			Line:    second.Line, Column: second.Column,
		}
	case !errors.Is(err, io.EOF):
		extra = &Issue{
			Message: "content after the first YAML document is not read: " + err.Error(),
			Line:    yamlErrorLine(err.Error()), Column: 1,
		}
	}
	if extra != nil {
		extra.Path, extra.Code = "<root>", "doc.multidoc"
	}
	return &first, extra, nil
}

var yamlLineRE = regexp.MustCompile(`\bline (\d+)\b`)

// yamlErrorLine returns the line a yaml.v3 error message names. The parser
// gives a line and no column, and no line at all for an error on the first.
func yamlErrorLine(message string) int {
	if m := yamlLineRE.FindStringSubmatch(message); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	return 1
}

type position struct{ line, column int }

// tabIndents returns the first tab in the leading white space of each line,
// leaving out the lines YAML reads as text: the body of a block scalar and
// the continuation lines of a quoted scalar. It reads the text and not the
// nodes, because a tab used as indentation is what stops YAML from parsing.
// The scan is approximate where YAML is ambiguous without a parser; it errs
// towards not reporting.
func tabIndents(text []byte) []position {
	var out []position
	var s lineScanner
	for i, line := range strings.Split(string(text), "\n") {
		if column := s.next(line); column > 0 {
			out = append(out, position{line: i + 1, column: column})
		}
	}
	return out
}

// lineScanner carries what one line of YAML leaves open for the next.
type lineScanner struct {
	quote       byte // quote character of a scalar still open, 0 when none
	flow        int  // depth of [ ] and { }
	block       bool // in the body of a block scalar
	blockIndent int  // column the body must be indented beyond
}

// next reads one line and returns the column of a tab in its indentation,
// or 0.
func (s *lineScanner) next(line string) int {
	if s.quote != 0 {
		end := closingQuote(line, 0, s.quote)
		if end < 0 {
			return 0
		}
		s.quote = 0
		s.scan(line, end)
		return 0
	}
	content := strings.TrimLeft(line, " \t")
	lead := line[:len(line)-len(content)]
	indent := len(lead) - len(strings.TrimLeft(lead, " ")) // spaces before any tab
	tab := strings.IndexByte(lead, '\t')
	if s.block {
		if indent > s.blockIndent || (content == "" && tab < 0) {
			return 0 // body, or a blank line that may belong to it
		}
		if content != "" {
			s.block = false
		}
	}
	if content != "" {
		s.scan(line, len(lead))
	}
	return tab + 1
}

// blockHeaderRE matches what may follow the | or > of a block scalar header.
var blockHeaderRE = regexp.MustCompile(`^(?:[+-][1-9]?|[1-9][+-]?)?(?:[ \t]+#.*|[ \t]*)$`)

// scan reads a line from pos, past its indentation, and records whether it
// ends inside a quoted scalar or opens a block scalar.
func (s *lineScanner) scan(line string, pos int) {
	isSpace := func(i int) bool { return i >= len(line) || line[i] == ' ' || line[i] == '\t' }

	// A block scalar must be indented beyond its parent: the key that follows
	// any "- " markers, or the last marker when the scalar is the item itself.
	dash := -1
	for pos < len(line) && line[pos] == '-' && isSpace(pos+1) {
		dash = pos
		for pos++; pos < len(line) && isSpace(pos); pos++ {
		}
	}
	key := pos

	start := true // at the start of a value, where a quote or a | opens a scalar
	for i := pos; i < len(line); i++ {
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
		case c == '#' && (i == 0 || isSpace(i-1)):
			return // comment
		case (c == '"' || c == '\'') && start:
			end := closingQuote(line, i+1, c)
			if end < 0 {
				s.quote = c
				return
			}
			i, start = end-1, false
		case (c == '|' || c == '>') && start && s.flow == 0 && blockHeaderRE.MatchString(line[i+1:]):
			s.block, s.blockIndent = true, key
			if i == key && dash >= 0 {
				s.blockIndent = dash
			} else if i == key {
				s.blockIndent = key - 1 // the key is on an earlier line
			}
			return
		case (c == ']' || c == '}') && s.flow > 0:
			s.flow--
			start = false
		case (c == '[' || c == '{') && (start || s.flow > 0):
			s.flow++
			start = true
		case c == ',' && s.flow > 0, c == ':' && isSpace(i+1):
			start = true
		case (c == '!' || c == '&') && start:
			for !isSpace(i + 1) { // a tag or an anchor ahead of the value
				i++
			}
		default:
			start = false
		}
	}
}

// closingQuote returns the index after the quote that closes a scalar opened
// before from, or -1 when the line ends inside it.
func closingQuote(line string, from int, quote byte) int {
	for i := from; i < len(line); i++ {
		switch {
		case quote == '"' && line[i] == '\\':
			i++ // escaped character
		case line[i] == quote && quote == '\'' && i+1 < len(line) && line[i+1] == '\'':
			i++ // '' is a quote inside single quotes
		case line[i] == quote:
			return i + 1
		}
	}
	return -1
}

// --- node checks ---

// checkNodes walks the node tree for anchors, aliases and merge keys
// (doc.anchors), keys set twice (yaml.duplicate_key) and indentation off the
// two-space step (yaml.indent, once per line). An alias is a leaf: the walk
// goes through Content only, so an anchor that contains its own alias ends.
func (l *linter) checkNodes(n *yaml.Node, path string, indented map[int]bool) {
	anchors := func(at *yaml.Node, path, received string) {
		l.bag.Add(Issue{
			Path: path, Code: "doc.anchors", Severity: l.docSeverity(),
			Message:  "YAML anchors, aliases and merge keys are not supported; write the value out",
			Received: received, ReceivedKind: "string", Line: at.Line, Column: at.Column,
		})
	}
	indent := func(at *yaml.Node, path string) {
		// Nodes built around a fragment have no position.
		if at.Line == 0 || indented[at.Line] {
			return
		}
		indented[at.Line] = true
		if (at.Column-1)%2 != 0 {
			l.bag.Add(Issue{
				Path: path, Code: "yaml.indent", Severity: SeverityWarning,
				Message:  "indentation is not a multiple of two spaces",
				Received: strconv.Itoa(at.Column - 1), ReceivedKind: "int", Line: at.Line, Column: at.Column,
			})
		}
	}

	if n.Anchor != "" {
		anchors(n, path, "&"+n.Anchor)
	}
	block := n.Style&yaml.FlowStyle == 0
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			l.checkNodes(c, path, indented)
		}
	case yaml.AliasNode:
		anchors(n, path, "*"+n.Value)
	case yaml.MappingNode:
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			kp := joinPath(path, k.Value)
			switch {
			case k.Tag == "!!merge":
				anchors(k, kp, k.Value)
			case k.Kind == yaml.ScalarNode && seen[k.Value]:
				l.bag.Add(Issue{
					Path: kp, Code: "yaml.duplicate_key", Severity: l.docSeverity(),
					Message:  fmt.Sprintf("key %q is set more than once in this mapping", k.Value),
					Received: k.Value, ReceivedKind: "string", Line: k.Line, Column: k.Column,
				})
			}
			seen[k.Value] = true
			if block {
				indent(k, kp)
			}
			l.checkNodes(k, kp, indented) // a key may carry an anchor or be an alias
			l.checkNodes(v, kp, indented)
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			ip := fmt.Sprintf("%s[%d]", path, i)
			if block {
				indent(c, ip)
			}
			l.checkNodes(c, ip, indented)
		}
	}
}

// --- advisory warnings ---

// advise adds the warnings Validate does not give: empty sections, header
// profiles that do nothing, profile names outside the usual pattern, values
// outside a catalogue AdvisoryPattern, and @names that match no matcher.
func (l *linter) advise(doc *Document, root *yaml.Node) {
	top := documentMapping(root)
	if top == nil {
		return
	}
	if k, helpers := mapEntry(top, "helpers"); helpers != nil && helpers.Kind == yaml.MappingNode {
		if len(helpers.Content) == 0 {
			l.warn("section.empty", "helpers", "section is empty", "", k)
		}
		for i := 0; i+1 < len(helpers.Content); i += 2 {
			l.adviseHelper(helpers.Content[i], helpers.Content[i+1])
		}
	}
	if k, sites := mapEntry(top, "sites"); sites != nil && sites.Kind == yaml.SequenceNode && len(sites.Content) == 0 {
		l.warn("section.empty", "sites", "section is empty", "", k)
	}

	atNames := map[string]bool{}
	for _, id := range MatcherIdentities(doc) {
		atNames[id.AtName] = true
	}
	patterns := map[string]*regexp.Regexp{}
	walkFields(root, func(objPath string, f Field, v *yaml.Node) {
		path := joinPath(objPath, f.Key)
		if f.AdvisoryPattern != "" {
			re, ok := patterns[f.AdvisoryPattern]
			if !ok {
				re, _ = regexp.Compile(f.AdvisoryPattern)
				patterns[f.AdvisoryPattern] = re
			}
			check := func(path string, n *yaml.Node) {
				if value, ok := scalarText(n); ok && re != nil && !re.MatchString(value) {
					l.warn("value.pattern", path, "value does not match "+f.AdvisoryPattern, value, n)
				}
			}
			if v.Kind == yaml.SequenceNode {
				for i, item := range v.Content {
					check(fmt.Sprintf("%s[%d]", path, i), item)
				}
			} else {
				check(path, v)
			}
		}
		if value, ok := scalarText(v); ok && isMatcherField(f) {
			for _, name := range atTokens(value) {
				if !atNames[name] {
					l.warn("xref.matcher_at", path, fmt.Sprintf("@%s is not the name of a matcher in helpers.matchers", name), "@"+name, v)
				}
			}
		}
	})
}

// adviseHelper checks one of the maps under helpers.
func (l *linter) adviseHelper(k, v *yaml.Node) {
	if !helpersKeys[k.Value] {
		return
	}
	path := "helpers." + k.Value
	if v.Tag == "!!null" || (v.Kind == yaml.MappingNode && len(v.Content) == 0) {
		l.warn("section.empty", path, "section is empty", "", k)
	}
	if v.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(v.Content); i += 2 {
		name, profile := v.Content[i], v.Content[i+1]
		// The decoder enforces this pattern on matcher and reverse_proxy keys
		// only (matcher.profile_name); elsewhere it is advice.
		if (k.Value == "headers" || k.Value == "filters") && !isProfileName(name.Value) {
			l.warn("profile.name", path+"."+name.Value, "profile key should match "+matcherAtNameRE.String(), name.Value, name)
		}
		if k.Value == "headers" && profile.Kind == yaml.MappingNode {
			_, set := mapEntry(profile, "set")
			_, strip := mapEntry(profile, "strip")
			if !hasItems(set) && !hasItems(strip) {
				l.warn("headers.empty", path+"."+name.Value, "must define at least one of 'set' or 'strip'", "", name)
			}
		}
	}
}

func hasItems(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.SequenceNode && len(n.Content) > 0
}

// --- fragments ---

// decodeFragment decodes the fragment's value at its place in a document of
// its own and returns that document, decoded and as nodes.
func (l *linter) decodeFragment(frag *fragment, text []byte, parsed *yaml.Node, err error) (*Document, *yaml.Node) {
	if err != nil && !errors.Is(err, io.EOF) {
		_, issues := Decode(text) // the parse error, as Decode words it
		l.addAll(issues)
		return nil, nil
	}
	if parsed == nil || len(parsed.Content) == 0 || parsed.Content[0].Tag == "!!null" {
		l.bag.Add(Issue{Path: frag.path, Code: "scope.empty", Message: "fragment is empty"})
		return nil, nil
	}
	value := parsed.Content[0]

	node := value
	switch frag.sec.Kind {
	case KindMap:
		node = mappingOf(frag.name, node)
	case KindList:
		node = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{node}}
	}
	keys := strings.Split(frag.sec.YAMLPath, ".")
	for i := len(keys) - 1; i >= 0; i-- {
		node = mappingOf(keys[i], node)
	}
	doc, issues := decodeMapping(node)
	l.addAll(issues)
	l.checkScope(frag, value)
	return doc, &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{node}}
}

func mappingOf(key string, value *yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value,
	}}
}

// checkScope reports keys of a fragment that belong to the document or to
// helpers rather than to its section (scope.out_of_scope), and a list item
// whose name field differs from the name it is filed under
// (template.name_mismatch).
func (l *linter) checkScope(frag *fragment, value *yaml.Node) {
	if value.Kind != yaml.MappingNode {
		return
	}
	own := map[string]bool{}
	for _, f := range frag.sec.Fields {
		own[f.Key] = true
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		k, v := value.Content[i], value.Content[i+1]
		path := frag.path + "." + k.Value
		if (rootKeys[k.Value] || helpersKeys[k.Value]) && !own[k.Value] {
			l.bag.Add(Issue{
				Path: path, Code: "scope.out_of_scope",
				Message:  fmt.Sprintf("%q cannot be declared in a %s fragment", k.Value, frag.sec.ID),
				Received: k.Value, ReceivedKind: "string", Line: k.Line, Column: k.Column,
			})
		}
		named := frag.sec.KeyField != "" && k.Value == frag.sec.KeyField
		if got, ok := scalarText(v); ok && named && frag.name != "" && got != frag.name {
			l.bag.Add(Issue{
				Path: path, Code: "template.name_mismatch",
				Message:  fmt.Sprintf("%s %q differs from the name %q", k.Value, got, frag.name),
				Received: got, ReceivedKind: "string", Line: v.Line, Column: v.Column,
			})
		}
	}
}

// decodeMapping is the body of Decode for a document that exists as nodes
// rather than text, which is what a wrapped fragment is. Decode remains the
// decoder of files; TestDecodeMappingMatchesDecode binds the two.
func decodeMapping(docNode *yaml.Node) (*Document, []Issue) {
	var bag IssueBag
	doc := &Document{
		Headers:        map[string]HeaderProfile{},
		Filters:        map[string]FilterProfile{},
		Matchers:       map[string]MatcherProfile{},
		ReverseProxies: map[string]ReverseProxy{},
	}
	for i := 0; i+1 < len(docNode.Content); i += 2 {
		keyNode := docNode.Content[i]
		valNode := docNode.Content[i+1]
		switch keyNode.Value {
		case "paths":
			doc.Paths = decodePaths(valNode, &bag)
		case "helpers":
			decodeHelpers(valNode, doc, &bag)
		case "force_rebuild":
			doc.ForceRebuild = decodeBoolPtr(valNode, "force_rebuild", &bag)
		case "coraza":
			doc.Coraza = decodeCoraza(valNode, &bag)
		case "fingerprints":
			doc.Fingerprints = decodeFingerprints(valNode, &bag)
		case "honeypot":
			doc.Honeypot = decodeHoneypot(valNode, &bag)
		case "Caddyfile":
			cf := decodeCaddyfile(valNode, &bag)
			doc.Caddyfile = &cf
		case "sites":
			doc.Sites = decodeSites(valNode, &bag)
		default:
			bag.Add(Issue{
				Path: keyNode.Value, Message: "unknown key", Code: "root.unknown_key",
				Line: keyNode.Line, Column: keyNode.Column, Received: keyNode.Value, ReceivedKind: "string",
			})
		}
	}
	if doc.Coraza == nil {
		cfg := DefaultCorazaConfig()
		doc.Coraza = &cfg
	}
	if doc.Fingerprints == nil {
		cfg := DefaultFingerprintsConfig()
		doc.Fingerprints = &cfg
	}
	if doc.Honeypot == nil {
		cfg := DefaultHoneypotConfig()
		doc.Honeypot = &cfg
	}
	return doc, bag.Items()
}

// --- result ---

// crossSection reports whether a code checks one section against another.
func crossSection(code string) bool {
	switch code {
	case "honeypot.sites_unknown", "honeypot.client_ip_requires_trusted_proxies", "sites.honeypot_not_participating":
		return true
	}
	return strings.HasPrefix(code, "xref.")
}

// issues returns the collected issues: for a fragment those under its path,
// each with a position where its path names a node, de-duplicated and sorted
// by line then column.
func (l *linter) issues(root *yaml.Node, frag *fragment) []Issue {
	type key struct {
		code, path, message string
		line                int
	}
	seen := map[key]bool{}
	out := make([]Issue, 0, l.bag.Len())
	for _, iss := range l.bag.Items() {
		if frag != nil {
			under := iss.Path == frag.path || strings.HasPrefix(iss.Path, frag.path+".") || strings.HasPrefix(iss.Path, frag.path+"[")
			if !under && iss.Path != "<root>" {
				continue
			}
			if crossSection(iss.Code) {
				iss.Severity = SeverityWarning
			}
		}
		switch {
		case iss.Line != 0:
		case iss.Code == "yaml.parse":
			iss.Line, iss.Column = yamlErrorLine(iss.Message), 1
		default:
			iss.Line, iss.Column = locate(root, iss.Path)
		}
		k := key{iss.Code, iss.Path, iss.Message, iss.Line}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, iss)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Column < out[j].Column
	})
	return out
}

// locate returns the position of the node an issue path names: the key of a
// mapping entry, or a sequence item. A path that stops resolving part-way,
// as that of a missing required key does, gives the deepest node found; one
// that names nothing gives 0, 0. Keys may hold dots, so each step takes the
// longest key that fits.
func locate(root *yaml.Node, path string) (line, column int) {
	n := documentMapping(root)
	for rest := path; n != nil && rest != ""; {
		var next *yaml.Node
		switch n.Kind {
		case yaml.MappingNode:
			rest = strings.TrimPrefix(rest, ".")
			var k *yaml.Node
			for i := 0; i+1 < len(n.Content); i += 2 {
				c := n.Content[i]
				tail, ok := strings.CutPrefix(rest, c.Value)
				if !ok || c.Value == "" || (tail != "" && tail[0] != '.' && tail[0] != '[') {
					continue
				}
				if k == nil || len(c.Value) >= len(k.Value) { // of equal keys the last, as the decoders keep
					k, next = c, n.Content[i+1]
				}
			}
			if k == nil {
				return line, column
			}
			rest = rest[len(k.Value):]
			if at := k; at.Line != 0 {
				line, column = at.Line, at.Column
			} else if next.Line != 0 { // a key built around a fragment
				line, column = next.Line, next.Column
			}
		case yaml.SequenceNode:
			end := strings.IndexByte(rest, ']')
			if !strings.HasPrefix(rest, "[") || end < 0 {
				return line, column
			}
			i, err := strconv.Atoi(rest[1:end])
			if err != nil || i < 0 || i >= len(n.Content) {
				return line, column
			}
			next, rest = n.Content[i], rest[end+1:]
			line, column = next.Line, next.Column
		default:
			return line, column
		}
		n = next
	}
	return line, column
}
