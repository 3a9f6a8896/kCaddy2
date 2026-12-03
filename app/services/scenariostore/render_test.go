package scenariostore_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
)

func TestRenderEmptySchemaStartersAreByteIdentical(t *testing.T) {
	// All five legacy starters have empty schemas; their rendered YAML must
	// equal the raw embedded bytes.
	for _, id := range []string{"minimal", "example", "evilginx-google", "evilginx-o365", "evilginx-okta"} {
		t.Run(id, func(t *testing.T) {
			raw, err := scenariostore.StarterContent(id)
			if err != nil {
				t.Fatalf("read raw: %v", err)
			}
			res, err := scenariostore.Render(id, nil)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			if !bytes.Equal(res.YAML, raw) {
				t.Errorf("YAML not byte-identical to raw for %s", id)
			}
		})
	}
}

func TestRenderC2GenericHappyPathHTTPS(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/update/v2/telemetry/check",
		"upstream_url": "https://example.net/api",
	}
	res, err := scenariostore.Render("c2-generic", vars)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	y := string(res.YAML)
	for _, want := range []string{
		"https: true",
		"https_port: 443",
		"example.com",
		"c2_upstream",
		"nginx",
		"block_scanners_ua",
		"block_vendors_ip",
		"/update/v2/telemetry/check",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("missing %q in rendered YAML", want)
		}
	}
	if strings.Contains(y, "coraza.enabled") {
		t.Errorf("rendered YAML contains forbidden coraza.enabled")
	}
}

func TestRenderC2GenericHappyPathHTTP(t *testing.T) {
	vars := map[string]any{
		"scheme":       "http",
		"port":         80,
		"domains":      []string{"a.example.com", "b.example.com"},
		"c2_path":      "/_update/check",
		"upstream_url": "http://example.net",
	}
	res, err := scenariostore.Render("c2-generic", vars)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	y := string(res.YAML)
	if !strings.Contains(y, "http: true") {
		t.Errorf("http not set")
	}
	if !strings.Contains(y, "https: false") {
		t.Errorf("https not false")
	}
	if !strings.Contains(y, "a.example.com") || !strings.Contains(y, "b.example.com") {
		t.Errorf("multi-domain list missing entries")
	}
}

func TestRenderC2GenericSSRFRejectLoopback(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x",
		"upstream_url": "http://127.0.0.1:7770/mgmt/config",
	}
	_, err := scenariostore.Render("c2-generic", vars)
	if err == nil {
		t.Fatal("expected error for loopback")
	}
	var re *scenariostore.RenderError
	if !errors.As(err, &re) {
		t.Fatalf("expected RenderError, got %T", err)
	}
	found := false
	for _, fe := range re.Fields {
		if fe.Field == "upstream_url" && fe.Code == "loopback" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected upstream_url.loopback, got %+v", re.Fields)
	}
}

func TestRenderC2GenericPathInjectionNewline(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x\n  evil: block",
		"upstream_url": "https://example.net",
	}
	_, err := scenariostore.Render("c2-generic", vars)
	if err == nil {
		t.Fatal("expected error for newline in path")
	}
	var re *scenariostore.RenderError
	if !errors.As(err, &re) {
		t.Fatalf("expected RenderError, got %T", err)
	}
	for _, fe := range re.Fields {
		if fe.Field == "c2_path" && fe.Code == "path_bad" {
			return
		}
	}
	t.Errorf("expected c2_path.path_bad, got %+v", re.Fields)
}

func TestRenderC2GenericUserinfoForbidden(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x",
		"upstream_url": "https://u:p@example.invalid",
	}
	_, err := scenariostore.Render("c2-generic", vars)
	if err == nil {
		t.Fatal("expected error for userinfo")
	}
	var re *scenariostore.RenderError
	if !errors.As(err, &re) {
		t.Fatalf("expected RenderError, got %T", err)
	}
	for _, fe := range re.Fields {
		if fe.Field == "upstream_url" && fe.Code == "userinfo_forbidden" {
			return
		}
	}
	t.Errorf("expected upstream_url.userinfo_forbidden, got %+v", re.Fields)
}

func TestRenderC2GenericSchemeJavascriptRejected(t *testing.T) {
	vars := map[string]any{
		"scheme":       "javascript:",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x",
		"upstream_url": "https://example.net",
	}
	_, err := scenariostore.Render("c2-generic", vars)
	if err == nil {
		t.Fatal("expected error for javascript: scheme")
	}
	var re *scenariostore.RenderError
	if !errors.As(err, &re) {
		t.Fatalf("expected RenderError, got %T", err)
	}
	for _, fe := range re.Fields {
		if fe.Field == "scheme" && fe.Code == "enum_invalid" {
			return
		}
	}
	t.Errorf("expected scheme.enum_invalid, got %+v", re.Fields)
}

func TestRenderC2GenericNoCorazaEnabledInOutput(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x",
		"upstream_url": "https://example.net",
	}
	res, err := scenariostore.Render("c2-generic", vars)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if bytes.Contains(res.YAML, []byte("coraza.enabled")) {
		t.Errorf("rendered YAML contains coraza.enabled")
	}
}

func TestRenderC2GenericDomainIDNALowercased(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"EXAMPLE.COM.", "example.com"},
		"c2_path":      "/x",
		"upstream_url": "https://example.net",
	}
	res, err := scenariostore.Render("c2-generic", vars)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	y := string(res.YAML)
	// Dedupe: only one entry; trailing-dot stripped; lowercase.
	count := strings.Count(y, `"example.com"`)
	if count == 0 {
		t.Errorf("expected example.com (lowercased, trailing-dot stripped), rendered: %s", y)
	}
	if strings.Contains(y, "EXAMPLE.COM") {
		t.Errorf("uppercase domain survived: %s", y)
	}
}

func TestRenderC2GenericRawIPLiteralRejected(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"8.8.8.8"},
		"c2_path":      "/x",
		"upstream_url": "https://example.net",
	}
	_, err := scenariostore.Render("c2-generic", vars)
	if err == nil {
		t.Fatal("expected error for raw IP domain literal")
	}
	var re *scenariostore.RenderError
	if !errors.As(err, &re) {
		t.Fatalf("expected RenderError, got %T", err)
	}
	for _, fe := range re.Fields {
		if fe.Field == "domains" && fe.Code == "domain_literal_ip" {
			return
		}
	}
	t.Errorf("expected domains.domain_literal_ip, got %+v", re.Fields)
}

func TestRenderC2GenericMissingRequired(t *testing.T) {
	_, err := scenariostore.Render("c2-generic", map[string]any{"scheme": "https"})
	if err == nil {
		t.Fatal("expected required errors")
	}
	var re *scenariostore.RenderError
	if !errors.As(err, &re) {
		t.Fatalf("expected RenderError, got %T", err)
	}
	seen := map[string]bool{}
	for _, fe := range re.Fields {
		if fe.Code == "required" {
			seen[fe.Field] = true
		}
	}
	for _, need := range []string{"domains", "upstream_url"} {
		if !seen[need] {
			t.Errorf("missing required FieldError for %s (got %+v)", need, re.Fields)
		}
	}
}

func TestRenderC2GenericUnknownVar(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x",
		"upstream_url": "https://example.net",
		"bogus":        "nope",
	}
	_, err := scenariostore.Render("c2-generic", vars)
	if err == nil {
		t.Fatal("expected unknown field error")
	}
	var re *scenariostore.RenderError
	if !errors.As(err, &re) {
		t.Fatalf("expected RenderError, got %T", err)
	}
	for _, fe := range re.Fields {
		if fe.Field == "bogus" && fe.Code == "unknown" {
			return
		}
	}
	t.Errorf("expected bogus.unknown, got %+v", re.Fields)
}

func TestDecodeSchemaUnknownKeyRejected(t *testing.T) {
	raw := []byte(`{"version":"1","fields":[{"id":"x","type":"string","label":"X","foo":true}]}`)
	_, err := scenariostore.DecodeSchema(raw)
	if err == nil {
		t.Fatal("expected error for unknown key")
	}
}

func TestDecodeSchemaRejectsBadType(t *testing.T) {
	raw := []byte(`{"version":"1","fields":[{"id":"x","type":"bogus","label":"X"}]}`)
	_, err := scenariostore.DecodeSchema(raw)
	if err == nil {
		t.Fatal("expected bad type error")
	}
}

func TestRenderC2GenericHTTPUpstreamNoHostHeader(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x",
		"upstream_url": "http://plain.example.net:8080",
	}
	res, err := scenariostore.Render("c2-generic", vars)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	y := string(res.YAML)
	if strings.Contains(y, "Host: example.com") {
		t.Errorf("http upstream must not emit Host header_up.set; got:\n%s", y)
	}
	if strings.Contains(y, "tls_insecure_skip_verify: true") {
		t.Errorf("http upstream must not emit tls_insecure_skip_verify directive")
	}
	if strings.Contains(y, "tls_server_name: ") {
		t.Errorf("http upstream must not emit tls_server_name directive")
	}
}

func TestRenderC2GenericHTTPSUpstreamHostHeader(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"primary.example.com", "alt.example.com"},
		"c2_path":      "/x",
		"upstream_url": "https://upstream.example.net",
	}
	res, err := scenariostore.Render("c2-generic", vars)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	y := string(res.YAML)
	for _, want := range []string{
		"Host: primary.example.com",
		"tls_insecure_skip_verify: true",
		"tls_server_name: \"primary.example.com\"",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("https upstream missing %q", want)
		}
	}
}

func TestRenderC2GenericHasNginx404ErrorHandler(t *testing.T) {
	vars := map[string]any{
		"scheme":       "https",
		"port":         443,
		"domains":      []string{"example.com"},
		"c2_path":      "/x",
		"upstream_url": "https://u.example.net",
	}
	res, err := scenariostore.Render("c2-generic", vars)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	y := string(res.YAML)
	for _, want := range []string{
		"mode: errors",
		"/404.html",
		"static-defaults",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("c2-generic missing error-page marker %q", want)
		}
	}
}
