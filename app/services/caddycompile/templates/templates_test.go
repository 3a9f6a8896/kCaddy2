package templates_test

import (
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile/templates"
	"github.com/flosch/pongo2/v6"
)

func TestAllTemplatesEmbeddedAndLoadable(t *testing.T) {
	t.Parallel()
	if got := len(templates.AllTemplateNames); got != 16 {
		t.Fatalf("AllTemplateNames len = %d, want 16", got)
	}
	for _, name := range templates.AllTemplateNames {
		name := name
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tpl, err := templates.Load(name)
			if err != nil {
				t.Fatalf("Load(%q): %v", name, err)
			}
			if tpl == nil {
				t.Fatalf("Load(%q): nil template without error", name)
			}
		})
	}
}

func TestLoadMissingFailsLoudly(t *testing.T) {
	t.Parallel()
	tpl, err := templates.Load("does-not-exist.j2")
	if err == nil {
		t.Fatal("Load(missing): want error, got nil")
	}
	if tpl != nil {
		t.Fatal("Load(missing): want nil template on error")
	}
	if strings.TrimSpace(err.Error()) == "" {
		t.Fatal("Load(missing): empty error message")
	}

	tpl, err = templates.Load("")
	if err == nil || tpl != nil {
		t.Fatalf("Load(\"\"): want loud failure, got tpl=%v err=%v", tpl, err)
	}
}

func TestHeaderProfileSmokeRender(t *testing.T) {
	t.Parallel()
	out, err := templates.Render("headers/header_profile.j2", pongo2.Context{
		"strip_headers": []string{"Server", "X-Powered-By"},
		"set_headers": map[string]string{
			"X-Frame-Options": "DENY",
			"Server":          "kCaddy",
		},
		"defer": true,
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if out == "" {
		t.Fatal("Render: empty output (silent swallow?)")
	}
	for _, want := range []string{
		"header {",
		"-Server",
		"-X-Powered-By",
		`X-Frame-Options "DENY"`,
		`Server "kCaddy"`,
		"defer",
		"}",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q\n---\n%s\n---", want, out)
		}
	}
}
