package caddycompile

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/flosch/pongo2/v6"
)

// globalLoggerDirName is the audit/hit JSONL directory under LogDir.
const globalLoggerDirName = "global-logger"

// uncategorizedAuditBase is the wildcard catch-all audit filename.
const uncategorizedAuditBase = "uncategorized"

func corazaOrDefault(doc *caddyconfig.Document) caddyconfig.CorazaConfig {
	if doc != nil && doc.Coraza != nil {
		return *doc.Coraza
	}
	return caddyconfig.DefaultCorazaConfig()
}

func corazaTemplateVars(cfg caddyconfig.CorazaConfig, auditPath string) pongo2.Context {
	return pongo2.Context{
		"coraza_crs_enabled":         cfg.CRSEnabled,
		"coraza_request_body_access": cfg.RequestBodyAccess,
		"coraza_audit_log_parts":     cfg.AuditLogParts,
		"global_logger_audit_path":   auditPath,
	}
}

// fingerprintTemplateVars carries emit flags from Document.Fingerprints /
// Site.JA4UpstreamHeader into coraza_inject.j2 / main.caddy.j2.
// ja4_upstream_header is sanitizeHeaderName'd for Caddyfile emit; empty = no override.
func fingerprintTemplateVars(doc *caddyconfig.Document, site *caddyconfig.SiteConfig) pongo2.Context {
	ja4h := false
	if doc != nil && doc.Fingerprints != nil {
		ja4h = doc.Fingerprints.JA4H
	}
	upstream := ""
	if site != nil {
		upstream = sanitizeHeaderName(site.JA4UpstreamHeader)
	}
	return pongo2.Context{
		"ja4h_enabled":        ja4h,
		"ja4_upstream_header": upstream,
	}
}

// globalLoggerAuditPath builds {logDir}/global-logger/{sitenameSafe}.jsonl.
// sitenameSafe must already be filesystem-sanitized (safeCaddyFilename).
func globalLoggerAuditPath(logDir, sitenameSafe string) string {
	return filepath.Join(logDir, globalLoggerDirName, sitenameSafe+".jsonl")
}

// auditSitenameSafe returns the filesystem-safe audit basename from canonical sitename.
// Never uses group safe_name.
func auditSitenameSafe(site *caddyconfig.SiteConfig, domains []string) string {
	sn := ""
	if site != nil {
		sn = strings.TrimSpace(site.Sitename)
	}
	if sn == "" && len(domains) > 0 {
		sn = domains[0]
	}
	if sn == "" {
		sn = "site"
	}
	return safeCaddyFilename(sn, 64)
}

func parseDirMode(s string) os.FileMode {
	s = strings.TrimSpace(s)
	if s == "" {
		s = caddyconfig.DefaultCorazaDirMode
	}
	v, err := strconv.ParseUint(s, 8, 32)
	if err != nil {
		v, err = strconv.ParseUint(caddyconfig.DefaultCorazaDirMode, 8, 32)
		if err != nil {
			return 0o750
		}
	}
	return os.FileMode(v)
}

func ensureGlobalLoggerDir(logDir string, cfg caddyconfig.CorazaConfig) error {
	dir := filepath.Join(logDir, globalLoggerDirName)
	mode := parseDirMode(cfg.Rotation.DirMode)
	if err := os.MkdirAll(dir, mode); err != nil {
		return fmt.Errorf("caddycompile: mkdir global-logger: %w", err)
	}
	// MkdirAll honours umask; enforce configured mode on the leaf dir.
	if err := os.Chmod(dir, mode); err != nil {
		return fmt.Errorf("caddycompile: chmod global-logger: %w", err)
	}
	return nil
}

func customCaddyfileNoCorazaWarn(cf *caddyconfig.CaddyfileConfig) *caddyconfig.Issue {
	if cf == nil {
		return nil
	}
	if strings.TrimSpace(cf.CustomCaddyfile) == "" && strings.TrimSpace(cf.CustomCaddyfileAssetPath) == "" {
		return nil
	}
	return &caddyconfig.Issue{
		Path:     "Caddyfile.custom_caddyfile",
		Message:  "custom_caddyfile skips forced Coraza/JA4 inject; operator owns WAF audit logging",
		Code:     "custom_caddyfile_no_coraza_inject",
		Severity: caddyconfig.SeverityWarning,
	}
}

func hasBlockingIssues(issues []caddyconfig.Issue) bool {
	for _, iss := range issues {
		if iss.Severity != caddyconfig.SeverityWarning {
			return true
		}
	}
	return false
}
