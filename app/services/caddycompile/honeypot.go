package caddycompile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/flosch/pongo2/v6"
)

func honeypotOrDefault(doc *caddyconfig.Document) caddyconfig.HoneypotConfig {
	if doc != nil && doc.Honeypot != nil {
		return *doc.Honeypot
	}
	return caddyconfig.DefaultHoneypotConfig()
}

// honeypotListDirRel is the Caddyfile-relative path from the emitting file's
// directory to {assets}/signatures (slash-separated).
func honeypotListDirRel(emittingDir, assetsDir string) string {
	rel, err := filepath.Rel(emittingDir, filepath.Join(assetsDir, "signatures"))
	if err != nil {
		rel = filepath.Join("assets", "signatures")
	}
	return filepath.ToSlash(rel)
}

// honeypotTemplateVars feeds snippets/honeypot.j2 / coraza_inject.j2.
// site == nil is the :80 catch-all (participates only when SitesAll).
func honeypotTemplateVars(doc *caddyconfig.Document, site *caddyconfig.SiteConfig, listDirRel string) pongo2.Context {
	hp := honeypotOrDefault(doc)
	participating := false
	if site == nil {
		participating = hp.SitesAll
	} else {
		participating = hp.Participates(site.Sitename)
	}
	ipSource := hp.IPSource
	if ipSource != "client_ip" {
		ipSource = "remote_ip"
	}
	return pongo2.Context{
		"honeypot_participating": participating,
		"honeypot_block":         participating && hp.Mode == "block",
		"honeypot_trigger_path":  caddyconfig.SanitizeTriggerPath(hp.TriggerPath),
		"honeypot_ip_source":     ipSource,
		"honeypot_ua_header":     sanitizeHeaderName(hp.UAHeaderFor(site)),
		"honeypot_list_dir":      listDirRel,
	}
}

func trustedProxiesTemplateVars(doc *caddyconfig.Document) pongo2.Context {
	ctx := pongo2.Context{
		"trusted_proxies_configured": false,
		"trusted_proxies_ranges":     "",
		"trusted_proxies_headers":    "",
		"trusted_proxies_strict":     false,
	}
	if doc == nil || doc.Caddyfile == nil || doc.Caddyfile.TrustedProxies == nil {
		return ctx
	}
	tp := doc.Caddyfile.TrustedProxies
	headers := tp.Headers
	if len(headers) == 0 {
		headers = caddyconfig.DefaultTrustedProxyHeaders()
	}
	ctx["trusted_proxies_configured"] = true
	ctx["trusted_proxies_ranges"] = strings.Join(tp.Ranges, " ")
	ctx["trusted_proxies_headers"] = strings.Join(headers, " ")
	ctx["trusted_proxies_strict"] = tp.Strict
	return ctx
}

func ensureEmptySignatureLists(assetsDir string) error {
	dir := filepath.Join(assetsDir, "signatures")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("caddycompile: mkdir signatures: %w", err)
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		return fmt.Errorf("caddycompile: chmod signatures: %w", err)
	}
	const empty = "expression false\n"
	for _, name := range []string{"ip.caddy", "ua.caddy", "ja4.caddy"} {
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if os.IsExist(err) {
				continue
			}
			return fmt.Errorf("caddycompile: seed %s: %w", name, err)
		}
		_, werr := f.WriteString(empty)
		cerr := f.Close()
		if werr != nil {
			return fmt.Errorf("caddycompile: seed %s: %w", name, werr)
		}
		if cerr != nil {
			return fmt.Errorf("caddycompile: seed %s: %w", name, cerr)
		}
	}
	return nil
}
