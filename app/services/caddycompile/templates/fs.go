package templates

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"sync"

	"github.com/flosch/pongo2/v6"
)

//go:embed *.j2 filters/*.j2 headers/*.j2 helpers/*.j2 sites/*.j2 snippets/*.j2
var content embed.FS

// AllTemplateNames is the closed set of ported Jinja templates (+ Coraza inject).
var AllTemplateNames = []string{
	"block_directives.j2",
	"filters/filter_profile.j2",
	"headers/header_profile.j2",
	"helpers/matcher_macros.j2",
	"helpers/matcher_profile.j2",
	"helpers/reverse_proxy_snippet.j2",
	"main.caddy.j2",
	"sites/site.j2",
	"snippets/coraza_inject.j2",
	"snippets/error_directives.j2",
	"snippets/handle_blocks.j2",
	"snippets/honeypot.j2",
	"snippets/log_block.j2",
	"snippets/matchers_imports.j2",
	"snippets/reverse_proxy_block.j2",
	"snippets/reverse_proxy_handle_response.j2",
}

// rootFSLoader resolves include/import paths from the embed FS root (Jinja
// FileSystemLoader parity), not relative to the including template's directory.
type rootFSLoader struct {
	fsys fs.FS
}

func (l *rootFSLoader) Abs(_, name string) string {
	name = path.Clean(strings.TrimPrefix(name, "/"))
	if name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return name
	}
	return name
}

func (l *rootFSLoader) Get(name string) (io.Reader, error) {
	return l.fsys.Open(name)
}

var (
	setOnce sync.Once
	tplSet  *pongo2.TemplateSet
	setErr  error
)

func templateSet() (*pongo2.TemplateSet, error) {
	setOnce.Do(func() {
		registerFilters()
		pongo2.SetAutoescape(false)
		loader := &rootFSLoader{fsys: content}
		tplSet = pongo2.NewSet("caddycompile", loader)
		tplSet.Globals["empty_list"] = []any{}
		tplSet.Globals["tab"] = "\t"
		tplSet.Globals["tabs"] = func(n int) string {
			if n < 0 {
				n = 0
			}
			return strings.Repeat("\t", n)
		}
		tplSet.Globals["build_site_addrs"] = buildSiteAddrs
	})
	return tplSet, setErr
}

// Load returns a compiled template by root-relative name (e.g. "headers/header_profile.j2").
// Missing names fail loudly — never returns a nil template with a nil error.
func Load(name string) (*pongo2.Template, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("templates: empty template name")
	}
	set, err := templateSet()
	if err != nil {
		return nil, err
	}
	tpl, err := set.FromCache(name)
	if err != nil {
		return nil, fmt.Errorf("templates: load %q: %w", name, err)
	}
	if tpl == nil {
		return nil, fmt.Errorf("templates: load %q: nil template", name)
	}
	return tpl, nil
}

// Render loads name and executes it with ctx. Errors are never swallowed.
func Render(name string, ctx pongo2.Context) (string, error) {
	tpl, err := Load(name)
	if err != nil {
		return "", err
	}
	out, err := tpl.Execute(ctx)
	if err != nil {
		return "", fmt.Errorf("templates: render %q: %w", name, err)
	}
	return out, nil
}

// FS returns the embedded template filesystem (for tests / introspection).
func FS() embed.FS {
	return content
}
