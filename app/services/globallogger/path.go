package globallogger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyops"
)

const (
	// DirName is the audit/hit directory under LogDir.
	DirName = "global-logger"

	// DefaultDBFilename is the optional DuckDB cache under the kcaddy state dir.
	DefaultDBFilename = "globallogger.duckdb"

	// EnvDBPath overrides the optional DuckDB cache path.
	EnvDBPath = "KCADDY_GLOBALLOGGER_DB_PATH"

	// EnvLogDir overrides the resolved global-logger directory (absolute path to
	// the directory that contains *.jsonl, i.e. …/global-logger).
	EnvLogDir = "KCADDY_GLOBAL_LOGGER_DIR"

	// EnvRedirectorConfig is the redirector kcaddy.yaml used to resolve LogDir + site index.
	EnvRedirectorConfig = "KCADDY_REDIRECTOR_CONFIG"
)

// ResolveCachePath resolves the optional DuckDB query cache path:
//   - $KCADDY_GLOBALLOGGER_DB_PATH when set (parent created 0700)
//   - otherwise $XDG_STATE_HOME/kcaddy/globallogger.duckdb (same family as caddyops)
func ResolveCachePath() (string, error) {
	if p := os.Getenv(EnvDBPath); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return "", fmt.Errorf("globallogger: create db dir: %w", err)
		}
		return p, nil
	}
	opsPath, err := caddyops.ResolveDefaultPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(opsPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("globallogger: create db dir %q: %w", dir, err)
	}
	return filepath.Join(dir, DefaultDBFilename), nil
}

// GlobalLoggerDir joins logDir with DirName.
func GlobalLoggerDir(logDir string) string {
	return filepath.Join(logDir, DirName)
}

// ResolveLogDirFromDocument mirrors caddycompile path resolution for LogDir
// (paths.root + paths.log|logs). configPath is used when paths.root is empty.
func ResolveLogDirFromDocument(configPath string, doc *caddyconfig.Document) string {
	out := filepath.Dir(configPath)
	if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Root) != "" {
		out = strings.TrimSpace(doc.Paths.Root)
	}
	seg := "logs"
	if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Log) != "" {
		seg = strings.Trim(strings.TrimSpace(doc.Paths.Log), "/")
	}
	return filepath.Join(out, seg)
}

// ResolveGlobalLoggerDir picks the on-disk global-logger directory:
//  1. $KCADDY_GLOBAL_LOGGER_DIR when set
//  2. else Document-resolved LogDir/global-logger when doc != nil
//  3. else empty (caller treats as missing → empty page + warning)
func ResolveGlobalLoggerDir(configPath string, doc *caddyconfig.Document) string {
	if p := strings.TrimSpace(os.Getenv(EnvLogDir)); p != "" {
		return p
	}
	if doc == nil {
		return ""
	}
	return GlobalLoggerDir(ResolveLogDirFromDocument(configPath, doc))
}

// LoadRedirectorDocument reads and validates a redirector kcaddy.yaml.
// Returns nil document (not an error) when the path is missing.
func LoadRedirectorDocument(path string) (*caddyconfig.Document, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = strings.TrimSpace(os.Getenv(EnvRedirectorConfig))
	}
	if path == "" {
		path = "config/kcaddy.yaml"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("globallogger: read redirector config %q: %w", path, err)
	}
	doc, issues := caddyconfig.DecodeAndValidate(data)
	for _, iss := range issues {
		if iss.Severity != caddyconfig.SeverityWarning {
			return doc, fmt.Errorf("globallogger: redirector config invalid: %s (%s)", iss.Message, iss.Code)
		}
	}
	return doc, nil
}
