package caddycompile

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile/templates"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/flosch/pongo2/v6"
)

func generateFilters(doc *caddyconfig.Document, outRoot, assetsDir string) error {
	dir := filepath.Join(outRoot, "helpers", "filters")
	if err := cleanDir(dir); err != nil {
		return err
	}
	for _, name := range referencedFilterKeys(doc) {
		spec, ok := doc.Filters[name]
		if !ok {
			continue
		}
		lst, err := resolveFilterList(spec, assetsDir)
		if err != nil {
			return fmt.Errorf("caddycompile: filters %q: %w", name, err)
		}
		if len(lst) == 0 {
			continue
		}
		kind := spec.Kind
		if kind == "" {
			kind = "ip"
		}
		ftype := spec.Type
		if ftype == "" {
			ftype = "blacklist"
		}
		ctx := pongo2.Context{
			"profile_name": name,
			"type":         ftype,
			"kind":         kind,
			"list":         lst,
			"ua_regex":     "",
		}
		if kind == "ua" {
			ctx["ua_regex"] = uaPatternFromList(lst)
			ctx["list"] = []string{}
		} else {
			sources := filterSources(spec.Source)
			if len(sources) == 1 {
				ctx["ip_use_expression"] = false
				ctx["ip_matcher_directive"] = sources[0]
				ctx["ip_expression"] = ""
			} else {
				ctx["ip_use_expression"] = true
				ctx["ip_matcher_directive"] = ""
				ctx["ip_expression"] = ipFilterOrExpression(lst, sources)
			}
		}
		out, err := templates.Render("filters/filter_profile.j2", ctx)
		if err != nil {
			return fmt.Errorf("caddycompile: filters %q: %w", name, err)
		}
		if err := writeCaddyFile(filepath.Join(dir, name+".caddy"), out); err != nil {
			return err
		}
	}
	return nil
}

func filterSources(source any) []string {
	switch v := source.(type) {
	case nil:
		return []string{"remote_ip"}
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return []string{"remote_ip"}
		}
		return []string{s}
	case []string:
		var out []string
		for _, x := range v {
			if s := strings.TrimSpace(x); s != "" {
				out = append(out, s)
			}
		}
		if len(out) == 0 {
			return []string{"remote_ip"}
		}
		return out
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					out = append(out, t)
				}
			}
		}
		if len(out) == 0 {
			return []string{"remote_ip"}
		}
		return out
	default:
		return []string{"remote_ip"}
	}
}

func resolveFilterList(spec caddyconfig.FilterProfile, assetsDir string) ([]string, error) {
	var lst []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		lst = append(lst, s)
	}
	for _, x := range spec.List {
		add(x)
	}
	lf := strings.TrimSpace(spec.ListFile)
	if lf != "" {
		path := filepath.Join(assetsDir, strings.TrimPrefix(lf, "/"))
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("list_file not found: %s", path)
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			add(line)
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	return lst, nil
}

func uaPatternFromList(items []string) string {
	var parts []string
	for _, s := range items {
		s = regexp.QuoteMeta(strings.TrimSpace(s))
		if s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return "(?!)"
	}
	return "(?i)(?:" + strings.Join(parts, "|") + ")"
}

func celQuoteIP(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return "'" + s + "'"
}

func ipFilterOrExpression(cidrs, sources []string) string {
	var parts []string
	for _, src := range sources {
		args := make([]string, len(cidrs))
		for i, c := range cidrs {
			args[i] = celQuoteIP(c)
		}
		parts = append(parts, fmt.Sprintf("%s(%s)", src, strings.Join(args, ", ")))
	}
	return strings.Join(parts, " || ")
}
