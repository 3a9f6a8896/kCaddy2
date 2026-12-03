package caddycompile

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile/templates"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/flosch/pongo2/v6"
)

func generateMatchers(doc *caddyconfig.Document, outRoot string) error {
	dir := filepath.Join(outRoot, "helpers", "matchers")
	if err := cleanDir(dir); err != nil {
		return err
	}
	if len(doc.Matchers) == 0 {
		return nil
	}
	keys := make([]string, 0, len(doc.Matchers))
	for k := range doc.Matchers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		spec := doc.Matchers[key]
		if len(spec.Clauses) == 0 {
			continue
		}
		atName := strings.TrimSpace(spec.Name)
		if atName == "" {
			atName = key
		}
		out, err := templates.Render("helpers/matcher_profile.j2", pongo2.Context{
			"at_name": atName,
			"clauses": spec.Clauses,
		})
		if err != nil {
			return fmt.Errorf("caddycompile: matchers %q: %w", key, err)
		}
		if err := writeCaddyFile(filepath.Join(dir, key+".caddy"), out); err != nil {
			return err
		}
	}
	return nil
}

func generateReverseProxy(doc *caddyconfig.Document, outRoot string) error {
	dir := filepath.Join(outRoot, "helpers", "reverse_proxy")
	if err := cleanDir(dir); err != nil {
		return err
	}
	if len(doc.ReverseProxies) == 0 {
		return nil
	}
	keys := make([]string, 0, len(doc.ReverseProxies))
	for k := range doc.ReverseProxies {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		rp := reverseProxyToMap(doc.ReverseProxies[key], doc.Matchers)
		out, err := templates.Render("helpers/reverse_proxy_snippet.j2", pongo2.Context{
			"snippet_name":         key,
			"rp":                   rp,
			"matchers_path_prefix": "../matchers/",
		})
		if err != nil {
			return fmt.Errorf("caddycompile: reverse_proxy %q: %w", key, err)
		}
		if err := writeCaddyFile(filepath.Join(dir, key+".caddy"), out); err != nil {
			return err
		}
	}
	return nil
}
