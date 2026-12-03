package scenariostore

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/starterassets"
	"golang.org/x/net/idna"
	"gopkg.in/yaml.v3"
)

// RenderResult is the output of a successful Render call: the rendered YAML
// bytes (freshly round-tripped through yaml.v3) and advisory Warnings. The
// caller must not mutate YAML.
type RenderResult struct {
	YAML     []byte
	Warnings []string
}

// FieldError is one per-field validation problem. Code is a stable identifier
// callers may branch on (required, enum_invalid, port_range, string_too_long,
// control_char, template_delim, path_bad, path_too_long, url_parse,
// url_scheme, url_host, userinfo_forbidden, loopback, link_local, private,
// cloud_metadata, domain_empty, domain_idna, domain_literal_ip, domain_wildcard,
// domain_localhost, domain_too_many, domain_minitems, unknown, type_mismatch).
type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error reports the field and the human message.
func (e FieldError) Error() string {
	return fmt.Sprintf("%s: %s (%s)", e.Field, e.Message, e.Code)
}

// RenderError carries every per-field problem Render found plus an optional
// wrapped error (schema load, lint failure, template execution).
type RenderError struct {
	Fields []FieldError
	Err    error
}

// Error joins all field errors and the wrapped error into one string.
func (e *RenderError) Error() string {
	parts := make([]string, 0, len(e.Fields)+1)
	for _, f := range e.Fields {
		parts = append(parts, f.Error())
	}
	if e.Err != nil {
		parts = append(parts, e.Err.Error())
	}
	if len(parts) == 0 {
		return "scenariostore: render failed"
	}
	return "scenariostore: " + strings.Join(parts, "; ")
}

// Unwrap exposes the wrapped error for errors.Is/As.
func (e *RenderError) Unwrap() error { return e.Err }

// Render loads the starter identified by starterID, validates each supplied
// variable against its schema, executes the YAML template with a tightly
// scoped funcmap, round-trips the output through yaml.v3 to confirm it
// parses, and lints it with caddyconfig.Lint(DocChecksError, JailBase=""). On
// any failure Render returns a *RenderError with the fields that were wrong
// and no YAML payload. Starters with an empty schema render to byte-identical
// raw YAML (the embedded file is returned verbatim).
func Render(starterID string, vars map[string]any) (RenderResult, error) {
	if !isKnownStarter(starterID) {
		return RenderResult{}, &RenderError{Err: fmt.Errorf("unknown starter %q", starterID)}
	}
	schema, err := SchemaFor(starterID)
	if err != nil {
		return RenderResult{}, &RenderError{Err: err}
	}
	rawYAML, err := StarterContent(starterID)
	if err != nil {
		return RenderResult{}, &RenderError{Err: err}
	}
	// Empty-schema shortcut: byte-identical raw bytes, no template execution.
	if len(schema.Fields) == 0 {
		if err := assertNoCorazaEnabled(rawYAML); err != nil {
			return RenderResult{}, &RenderError{Err: err}
		}
		return RenderResult{YAML: rawYAML}, nil
	}
	ctx, ferrs := bindVariables(schema, vars)
	if len(ferrs) > 0 {
		return RenderResult{}, &RenderError{Fields: ferrs}
	}
	ctx["ScannerUAs"] = starterassets.ScannerUAs
	ctx["VendorIPs"] = starterassets.VendorIPs
	out, err := execTemplate(starterID, rawYAML, ctx)
	if err != nil {
		return RenderResult{}, &RenderError{Err: err}
	}
	// YAML sanity check — must parse.
	var tmp any
	if err := yaml.Unmarshal(out, &tmp); err != nil {
		return RenderResult{}, &RenderError{Err: fmt.Errorf("rendered YAML invalid: %w", err)}
	}
	// Lint.
	lintRes := caddyconfig.Lint(out, caddyconfig.LintOptions{DocChecks: caddyconfig.DocChecksError})
	if lintRes.HasErrors() {
		msgs := make([]string, 0, len(lintRes.Issues))
		for _, iss := range lintRes.Issues {
			if iss.Severity == caddyconfig.SeverityError {
				msgs = append(msgs, fmt.Sprintf("%s: %s [%s]", iss.Path, iss.Message, iss.Code))
			}
		}
		return RenderResult{}, &RenderError{Err: fmt.Errorf("lint errors: %s", strings.Join(msgs, "; "))}
	}
	if err := assertNoCorazaEnabled(out); err != nil {
		return RenderResult{}, &RenderError{Err: err}
	}
	warnings := []string{}
	for _, iss := range lintRes.Issues {
		if iss.Severity != caddyconfig.SeverityError {
			warnings = append(warnings, fmt.Sprintf("%s: %s [%s]", iss.Path, iss.Message, iss.Code))
		}
	}
	return RenderResult{YAML: out, Warnings: warnings}, nil
}

// assertNoCorazaEnabled rejects rendered YAML that contains the forbidden
// token "coraza.enabled". A literal appearance of the whole string is a bug
// in the starter template.
func assertNoCorazaEnabled(out []byte) error {
	if bytes.Contains(out, []byte("coraza.enabled")) {
		return errors.New("rendered YAML contains forbidden token coraza.enabled")
	}
	return nil
}

// bindVariables walks the schema, coerces each var and collects FieldError
// entries. It also rejects unknown variable keys (schema-strict).
func bindVariables(schema Schema, vars map[string]any) (map[string]any, []FieldError) {
	var errs []FieldError
	ctx := map[string]any{}
	known := map[string]bool{}
	for _, f := range schema.Fields {
		known[f.ID] = true
		raw, present := vars[f.ID]
		if !present {
			if f.Default != nil {
				raw = f.Default
				present = true
			}
		}
		if !present {
			if f.Required {
				errs = append(errs, FieldError{Field: f.ID, Code: "required", Message: "required"})
			}
			continue
		}
		val, ferr := coerceField(f, raw)
		if ferr != nil {
			errs = append(errs, *ferr)
			continue
		}
		storeField(ctx, f, val)
	}
	for k := range vars {
		if !known[k] {
			errs = append(errs, FieldError{Field: k, Code: "unknown", Message: "no such field in schema"})
		}
	}
	return ctx, errs
}

// storeField writes the coerced value into ctx under a PascalCase key the
// Go template references: scheme -> Scheme, c2_path -> C2Path,
// upstream_url -> UpstreamURL (and sets UpstreamHTTPS, UpstreamHost helpers).
func storeField(ctx map[string]any, f SchemaField, val any) {
	switch f.ID {
	case "scheme":
		ctx["Scheme"] = val
	case "port":
		ctx["Port"] = val
	case "domains":
		ctx["Domains"] = val
	case "c2_path":
		ctx["C2Path"] = val
	case "upstream_url":
		u := val.(*url.URL)
		ctx["UpstreamURL"] = u.String()
		ctx["UpstreamHost"] = u.Host
		ctx["UpstreamHTTPS"] = u.Scheme == "https"
		ctx["UpstreamScheme"] = u.Scheme
	default:
		ctx[pascal(f.ID)] = val
	}
}

// pascal maps snake_case ids to PascalCase for unknown-field fallback.
func pascal(id string) string {
	parts := strings.Split(id, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "")
}

// pathAllowed is the RFC 3986 unreserved subset plus / . - _ ~ — the request
// said allowed [A-Za-z0-9._~/-]+. We add + for safety? No — spec said only
// listed set.
var pathAllowed = regexp.MustCompile(`^[A-Za-z0-9._~/-]+$`)

// coerceField runs type-specific validation and returns the coerced value or
// a FieldError.
func coerceField(f SchemaField, raw any) (any, *FieldError) {
	switch f.Type {
	case "enum":
		s, err := stringish(raw)
		if err != nil {
			return nil, &FieldError{Field: f.ID, Code: "type_mismatch", Message: "must be a string"}
		}
		for _, v := range f.Values {
			if v == s {
				return s, nil
			}
		}
		return nil, &FieldError{Field: f.ID, Code: "enum_invalid", Message: fmt.Sprintf("must be one of %v", f.Values)}
	case "port":
		p, err := intish(raw)
		if err != nil {
			return nil, &FieldError{Field: f.ID, Code: "type_mismatch", Message: "must be an integer"}
		}
		if p < 1 || p > 65535 {
			return nil, &FieldError{Field: f.ID, Code: "port_range", Message: "must be between 1 and 65535"}
		}
		return p, nil
	case "string":
		s, err := stringish(raw)
		if err != nil {
			return nil, &FieldError{Field: f.ID, Code: "type_mismatch", Message: "must be a string"}
		}
		s = strings.TrimSpace(s)
		if len(s) > 1024 {
			return nil, &FieldError{Field: f.ID, Code: "string_too_long", Message: "max 1024 chars"}
		}
		if idx := strings.IndexFunc(s, isControl); idx >= 0 {
			return nil, &FieldError{Field: f.ID, Code: "control_char", Message: "contains control character"}
		}
		if strings.ContainsAny(s, "{}") {
			return nil, &FieldError{Field: f.ID, Code: "template_delim", Message: "braces { } not allowed"}
		}
		return s, nil
	case "path":
		s, err := stringish(raw)
		if err != nil {
			return nil, &FieldError{Field: f.ID, Code: "type_mismatch", Message: "must be a string"}
		}
		if len(s) > 512 {
			return nil, &FieldError{Field: f.ID, Code: "path_too_long", Message: "max 512 chars"}
		}
		if !strings.HasPrefix(s, "/") {
			return nil, &FieldError{Field: f.ID, Code: "path_bad", Message: "must start with '/'"}
		}
		if strings.ContainsAny(s, "\n\r#?") {
			return nil, &FieldError{Field: f.ID, Code: "path_bad", Message: "contains disallowed character (newline, '#' or '?')"}
		}
		if !pathAllowed.MatchString(s) {
			return nil, &FieldError{Field: f.ID, Code: "path_bad", Message: "must match [A-Za-z0-9._~/-]+"}
		}
		return s, nil
	case "domain-list":
		list, ferr := coerceDomainList(f, raw)
		if ferr != nil {
			return nil, ferr
		}
		return list, nil
	case "url":
		s, err := stringish(raw)
		if err != nil {
			return nil, &FieldError{Field: f.ID, Code: "type_mismatch", Message: "must be a string"}
		}
		u, ferr := coerceURL(f.ID, s)
		if ferr != nil {
			return nil, ferr
		}
		return u, nil
	}
	return nil, &FieldError{Field: f.ID, Code: "unknown", Message: "unsupported type"}
}

func isControl(r rune) bool {
	if r == '\t' {
		return false
	}
	return r < 0x20 || r == 0x7f
}

// stringish accepts a string or a non-nil value with a canonical string form.
func stringish(raw any) (string, error) {
	switch v := raw.(type) {
	case string:
		return v, nil
	case fmt.Stringer:
		return v.String(), nil
	default:
		return "", fmt.Errorf("not a string: %T", raw)
	}
}

// intish accepts an int or a decimal string representation.
func intish(raw any) (int, error) {
	switch v := raw.(type) {
	case int:
		return v, nil
	case int32:
		return int(v), nil
	case int64:
		return int(v), nil
	case float64:
		if v != float64(int(v)) {
			return 0, fmt.Errorf("not integer: %v", v)
		}
		return int(v), nil
	case string:
		return strconv.Atoi(v)
	}
	return 0, fmt.Errorf("not an int: %T", raw)
}

// coerceDomainList accepts a []string, []any-of-strings, or a comma/newline
// separated string.
func coerceDomainList(f SchemaField, raw any) ([]string, *FieldError) {
	items := []string{}
	switch v := raw.(type) {
	case []string:
		items = append(items, v...)
	case []any:
		for _, it := range v {
			s, ok := it.(string)
			if !ok {
				return nil, &FieldError{Field: f.ID, Code: "type_mismatch", Message: "entries must be strings"}
			}
			items = append(items, s)
		}
	case string:
		for _, part := range splitDomainString(v) {
			items = append(items, part)
		}
	default:
		return nil, &FieldError{Field: f.ID, Code: "type_mismatch", Message: "must be a string or list of strings"}
	}
	if len(items) > 64 {
		return nil, &FieldError{Field: f.ID, Code: "domain_too_many", Message: "max 64 domains"}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, d := range items {
		d = strings.TrimSpace(d)
		d = strings.TrimSuffix(d, ".")
		d = strings.ToLower(d)
		if d == "" {
			continue
		}
		if strings.HasPrefix(d, "*.") || strings.Contains(d, "*") {
			return nil, &FieldError{Field: f.ID, Code: "domain_wildcard", Message: fmt.Sprintf("%q: wildcards not allowed", d)}
		}
		if d == "localhost" {
			return nil, &FieldError{Field: f.ID, Code: "domain_localhost", Message: "localhost not allowed"}
		}
		if ip := net.ParseIP(d); ip != nil {
			return nil, &FieldError{Field: f.ID, Code: "domain_literal_ip", Message: fmt.Sprintf("%q: raw IP literal not allowed", d)}
		}
		ascii, err := idna.Lookup.ToASCII(d)
		if err != nil {
			return nil, &FieldError{Field: f.ID, Code: "domain_idna", Message: fmt.Sprintf("%q: %v", d, err)}
		}
		if seen[ascii] {
			continue
		}
		seen[ascii] = true
		out = append(out, ascii)
	}
	min := f.MinItems
	if min <= 0 {
		min = 1
	}
	if len(out) < min {
		return nil, &FieldError{Field: f.ID, Code: "domain_minitems", Message: fmt.Sprintf("must contain at least %d entries", min)}
	}
	return out, nil
}

// splitDomainString splits on comma or newline.
func splitDomainString(s string) []string {
	rep := strings.NewReplacer(",", "\n", "\r", "\n").Replace(s)
	parts := strings.Split(rep, "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// coerceURL parses and vets the URL.
func coerceURL(field, s string) (*url.URL, *FieldError) {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil {
		return nil, &FieldError{Field: field, Code: "url_parse", Message: err.Error()}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, &FieldError{Field: field, Code: "url_scheme", Message: "scheme must be http or https"}
	}
	if u.User != nil {
		return nil, &FieldError{Field: field, Code: "userinfo_forbidden", Message: "userinfo not allowed"}
	}
	if u.Host == "" {
		return nil, &FieldError{Field: field, Code: "url_host", Message: "host is required"}
	}
	host := u.Hostname()
	if host == "" {
		return nil, &FieldError{Field: field, Code: "url_host", Message: "host is required"}
	}
	// SSRF guardrails.
	if ip := net.ParseIP(host); ip != nil {
		if ferr := vetSSRFIP(field, ip); ferr != nil {
			return nil, ferr
		}
	} else {
		// A literal hostname: the obvious catches.
		lower := strings.ToLower(host)
		if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
			return nil, &FieldError{Field: field, Code: "loopback", Message: "localhost not allowed"}
		}
	}
	return u, nil
}

// vetSSRFIP rejects loopback, link-local, private, and the cloud metadata
// endpoint 169.254.169.254.
func vetSSRFIP(field string, ip net.IP) *FieldError {
	if ip.Equal(net.IPv4(169, 254, 169, 254)) {
		return &FieldError{Field: field, Code: "cloud_metadata", Message: "cloud metadata IP not allowed"}
	}
	if ip.IsLoopback() {
		return &FieldError{Field: field, Code: "loopback", Message: "loopback IP not allowed"}
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return &FieldError{Field: field, Code: "link_local", Message: "link-local IP not allowed"}
	}
	if ip.IsPrivate() {
		return &FieldError{Field: field, Code: "private", Message: "private IP not allowed"}
	}
	return nil
}

// execTemplate runs the Go text/template over YAML with a scoped funcmap.
func execTemplate(id string, raw []byte, ctx map[string]any) ([]byte, error) {
	tpl := template.New(id).Option("missingkey=error").Funcs(template.FuncMap{
		"yamlQuote":      yamlQuoteFn,
		"yamlInlineList": yamlInlineListFn,
		"idx":            idxFn,
		"isHttps":        func(b bool) bool { return b },
		"upstreamHost":   func(s string) string { return s },
	})
	t, err := tpl.Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("template parse: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		return nil, fmt.Errorf("template execute: %w", err)
	}
	return buf.Bytes(), nil
}

// yamlQuoteFn returns a JSON-escaped double-quoted scalar safe to embed as a
// YAML string. yaml.v3 accepts JSON strings as YAML (YAML is a JSON superset),
// so json.Marshal gives us a conformant quoted scalar without ad-hoc escapes.
func yamlQuoteFn(v any) (string, error) {
	s, err := stringForYAML(v)
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// yamlInlineListFn emits ["a","b","c"] from any iterable of strings.
func yamlInlineListFn(v any) (string, error) {
	items, err := stringListForYAML(v)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		q, err := yamlQuoteFn(it)
		if err != nil {
			return "", err
		}
		parts = append(parts, q)
	}
	return "[" + strings.Join(parts, ",") + "]", nil
}

// idxFn is a 0-based list indexer.
func idxFn(list any, n int) (any, error) {
	switch v := list.(type) {
	case []string:
		if n < 0 || n >= len(v) {
			return nil, fmt.Errorf("idx out of range: %d", n)
		}
		return v[n], nil
	case []any:
		if n < 0 || n >= len(v) {
			return nil, fmt.Errorf("idx out of range: %d", n)
		}
		return v[n], nil
	}
	return nil, fmt.Errorf("idx: unsupported type %T", list)
}

func stringForYAML(v any) (string, error) {
	switch s := v.(type) {
	case string:
		return s, nil
	case int:
		return strconv.Itoa(s), nil
	case int64:
		return strconv.FormatInt(s, 10), nil
	case bool:
		return strconv.FormatBool(s), nil
	case fmt.Stringer:
		return s.String(), nil
	}
	return "", fmt.Errorf("yamlQuote: unsupported type %T", v)
}

func stringListForYAML(v any) ([]string, error) {
	switch l := v.(type) {
	case []string:
		return l, nil
	case []any:
		out := make([]string, 0, len(l))
		for _, it := range l {
			s, ok := it.(string)
			if !ok {
				return nil, fmt.Errorf("list entry not string: %T", it)
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, fmt.Errorf("yamlInlineList: unsupported type %T", v)
}
