package caddycompile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile/templates"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/flosch/pongo2/v6"
)

func generateSites(doc *caddyconfig.Document, outRoot string, paths Paths) error {
	sitesEnabled := filepath.Join(outRoot, "sites-enabled")
	if err := cleanDir(sitesEnabled); err != nil {
		return err
	}
	// Also remove leftover files from prior cleanDir (keep_dirs style already done).
	_ = os.MkdirAll(sitesEnabled, 0o755)

	coraza := corazaOrDefault(doc)
	wwwDir := paths.WWWDir

	groups := map[string][]*caddyconfig.SiteConfig{}
	var ungrouped []*caddyconfig.SiteConfig
	for i := range doc.Sites {
		s := &doc.Sites[i]
		if s.Enable != nil && !*s.Enable {
			continue
		}
		g := strings.TrimSpace(s.Group)
		if g != "" {
			groups[g] = append(groups[g], s)
		} else {
			ungrouped = append(ungrouped, s)
		}
	}

	for _, site := range ungrouped {
		domains := siteDomains(site)
		sn := strings.TrimSpace(site.Sitename)
		if sn == "" {
			sn = domains[0]
		}
		safe := safeCaddyFilename(sn, 64)
		if err := os.MkdirAll(filepath.Join(wwwDir, safe), 0o755); err != nil {
			return err
		}
		content, err := renderSite(doc, site, domains, safe, outRoot, paths, coraza)
		if err != nil {
			return err
		}
		if err := writeCaddyFile(filepath.Join(sitesEnabled, safe+".caddy"), content); err != nil {
			return err
		}
	}

	for groupName, list := range groups {
		safe := safeCaddyFilename(groupName, 64)
		if err := os.MkdirAll(filepath.Join(wwwDir, safe), 0o755); err != nil {
			return err
		}
		var parts []string
		for _, site := range list {
			domains := siteDomains(site)
			content, err := renderSite(doc, site, domains, safe, outRoot, paths, coraza)
			if err != nil {
				return err
			}
			parts = append(parts, content)
		}
		if err := writeCaddyFile(filepath.Join(sitesEnabled, safe+".caddy"), strings.Join(parts, "\n")); err != nil {
			return err
		}
	}
	return nil
}

func renderSite(
	doc *caddyconfig.Document,
	site *caddyconfig.SiteConfig,
	domains []string,
	safeName, outRoot string,
	paths Paths,
	coraza caddyconfig.CorazaConfig,
) (string, error) {
	siteMap := normalizeSiteMap(site, doc)
	block := siteBlockOptions(site, doc)
	// Merge response fields used by site.j2 from site map into block for respond matcher.
	if rb, ok := siteMap["response_body"]; ok {
		block["response_body"] = rb
	}
	if rc, ok := siteMap["response_code"]; ok {
		block["response_code"] = rc
	}

	auditSafe := auditSitenameSafe(site, domains)
	auditPath := globalLoggerAuditPath(paths.LogDir, auditSafe)

	ctx := pongo2.Context{
		"site":                   siteMap,
		"domains":                domains,
		"block":                  block,
		"safe_name":              safeName,
		"global_logger_sitename": auditSafe,
		"import_prefix":          "../",
		"www_dir":                paths.WWWDir,
		"log_dir":                paths.LogDir,
		"caddyfile_dir":          outRoot,
	}
	for k, v := range corazaTemplateVars(coraza, auditPath) {
		ctx[k] = v
	}
	for k, v := range fingerprintTemplateVars(doc, site) {
		ctx[k] = v
	}
	listDir := honeypotListDirRel(filepath.Join(paths.OutputRoot, "sites-enabled"), paths.AssetsDir)
	for k, v := range honeypotTemplateVars(doc, site, listDir) {
		ctx[k] = v
	}

	out, err := templates.Render("sites/site.j2", ctx)
	if err != nil {
		return "", fmt.Errorf("caddycompile: site %q: %w", safeName, err)
	}
	return out, nil
}
