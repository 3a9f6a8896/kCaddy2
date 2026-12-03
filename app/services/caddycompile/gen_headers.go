package caddycompile

import (
	"fmt"
	"path/filepath"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile/templates"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/flosch/pongo2/v6"
)

func generateHeaders(doc *caddyconfig.Document, outRoot string) error {
	dir := filepath.Join(outRoot, "helpers", "headers")
	if err := cleanDir(dir); err != nil {
		return err
	}
	for name, prof := range doc.Headers {
		setHeaders := map[string]string{}
		for _, item := range prof.Set {
			n, v, ok := parseHeaderKV(item)
			if !ok {
				continue
			}
			setHeaders[sanitizeHeaderName(n)] = escapeQuoted(v)
		}
		strip := make([]string, 0, len(prof.Strip))
		for _, n := range prof.Strip {
			if s := sanitizeHeaderName(n); s != "" {
				strip = append(strip, s)
			}
		}
		deferOn := prof.Defer != nil && *prof.Defer
		if len(setHeaders) == 0 && len(strip) == 0 && !deferOn {
			continue
		}
		out, err := templates.Render("headers/header_profile.j2", pongo2.Context{
			"set_headers":   setHeaders,
			"strip_headers": strip,
			"defer":         deferOn,
		})
		if err != nil {
			return fmt.Errorf("caddycompile: headers %q: %w", name, err)
		}
		if err := writeCaddyFile(filepath.Join(dir, name+".caddy"), out); err != nil {
			return err
		}
	}
	return nil
}
