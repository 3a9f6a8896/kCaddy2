package caddycompile

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile/templates"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/flosch/pongo2/v6"
)

func generateCaddyfile(doc *caddyconfig.Document, configPath string, paths Paths, outRoot string) error {
	cf := doc.Caddyfile
	if cf == nil {
		// Minimal Caddyfile with forced global Coraza/JA4 options + sites import.
		out, err := renderMinimalMainCaddyfile(doc, paths)
		if err != nil {
			return err
		}
		return writeCaddyFile(filepath.Join(outRoot, "Caddyfile"), out)
	}

	assetPath := strings.TrimSpace(cf.CustomCaddyfileAssetPath)
	if assetPath != "" {
		src := filepath.Join(paths.AssetsDir, strings.TrimPrefix(assetPath, "/"))
		return copyFileTo(src, filepath.Join(outRoot, "Caddyfile"))
	}
	custom := strings.TrimSpace(cf.CustomCaddyfile)
	if custom != "" {
		src := custom
		if !filepath.IsAbs(src) {
			src = filepath.Join(filepath.Dir(configPath), custom)
		}
		return copyFileTo(src, filepath.Join(outRoot, "Caddyfile"))
	}

	block := wildcardBlockOptions(doc)
	// always emit :80 Coraza catch-all → uncategorized.jsonl unless
	// the operator explicitly disables http under Caddyfile.http.
	httpOn, httpsOn := true, false
	httpPort, httpsPort := 80, 443
	if cf.HTTP != nil {
		httpOn = boolDefault(cf.HTTP.HTTP, true)
		httpsOn = boolDefault(cf.HTTP.HTTPS, false)
		httpPort = intDefault(cf.HTTP.HTTPPort, 80)
		httpsPort = intDefault(cf.HTTP.HTTPSPort, 443)
	}

	coraza := corazaOrDefault(doc)
	auditPath := globalLoggerAuditPath(paths.LogDir, uncategorizedAuditBase)

	ctx := pongo2.Context{
		"import_folders":               cf.ImportFolders,
		"import_prefix":                "",
		"import_reverse_proxy_helpers": len(doc.ReverseProxies) > 0,
		"block":                        block,
		"http_enabled":                 httpOn,
		"https_enabled":                httpsOn,
		"http_port":                    httpPort,
		"https_port":                   httpsPort,
		"encode":                       nilIfEmpty(cf.Encode),
		"www_dir":                      paths.WWWDir,
		"log_dir":                      paths.LogDir,
		"caddyfile_handle":             normalizeHandleList(cf.Handle, doc.Matchers),
		"caddyfile_custom_config":      nilIfEmpty(cf.CustomConfig),
		"global_logger_sitename":       uncategorizedAuditBase,
	}
	for k, v := range corazaTemplateVars(coraza, auditPath) {
		ctx[k] = v
	}
	for k, v := range fingerprintTemplateVars(doc, nil) {
		ctx[k] = v
	}
	listDir := honeypotListDirRel(paths.OutputRoot, paths.AssetsDir)
	for k, v := range honeypotTemplateVars(doc, nil, listDir) {
		ctx[k] = v
	}
	for k, v := range trustedProxiesTemplateVars(doc) {
		ctx[k] = v
	}
	if cf.AutoHTTPS != "" {
		ctx["auto_https"] = cf.AutoHTTPS
	}

	if cf.Log != nil {
		ctx["caddyfile_log"] = logToMap(cf.Log)
		ln := strings.TrimSpace(cf.Log.LoggerName)
		if ln == "" {
			ln = "global"
		}
		ctx["log_output_basename"] = safeCaddyFilename(ln, 64)
	}

	// default_page lives on block in Python get_wildcard_block_options
	if dp := strings.TrimSpace(cf.DefaultPage); dp != "" {
		block["default_page"] = dp
	}

	out, err := templates.Render("main.caddy.j2", ctx)
	if err != nil {
		return fmt.Errorf("caddycompile: Caddyfile: %w", err)
	}
	return writeCaddyFile(filepath.Join(outRoot, "Caddyfile"), out)
}

// renderMinimalMainCaddyfile emits global Coraza/JA4 options + :80 uncategorized
// catch-all + sites-enabled import when Caddyfile: is omitted from kcaddy.yaml.
func renderMinimalMainCaddyfile(doc *caddyconfig.Document, paths Paths) (string, error) {
	coraza := corazaOrDefault(doc)
	auditPath := globalLoggerAuditPath(paths.LogDir, uncategorizedAuditBase)
	ctx := pongo2.Context{
		"import_folders":               []string{"sites-enabled"},
		"import_prefix":                "",
		"import_reverse_proxy_helpers": doc != nil && len(doc.ReverseProxies) > 0,
		"block":                        map[string]any{},
		"http_enabled":                 true,
		"https_enabled":                false,
		"http_port":                    80,
		"https_port":                   443,
		"www_dir":                      paths.WWWDir,
		"log_dir":                      paths.LogDir,
		"global_logger_sitename":       uncategorizedAuditBase,
	}
	for k, v := range corazaTemplateVars(coraza, auditPath) {
		ctx[k] = v
	}
	for k, v := range fingerprintTemplateVars(doc, nil) {
		ctx[k] = v
	}
	listDir := honeypotListDirRel(paths.OutputRoot, paths.AssetsDir)
	for k, v := range honeypotTemplateVars(doc, nil, listDir) {
		ctx[k] = v
	}
	for k, v := range trustedProxiesTemplateVars(doc) {
		ctx[k] = v
	}
	out, err := templates.Render("main.caddy.j2", ctx)
	if err != nil {
		return "", fmt.Errorf("caddycompile: Caddyfile: %w", err)
	}
	return out, nil
}

func copyFileTo(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("caddycompile: open %s: %w", src, err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}
