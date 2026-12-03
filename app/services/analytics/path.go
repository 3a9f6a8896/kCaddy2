package analytics

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyops"
)

// DefaultDBFilename is the DuckDB analytics file under the resolved state dir.
const DefaultDBFilename = "analytics.duckdb"

// ResolveDefaultPath resolves the default analytics database path:
//   - $KCADDY_ANALYTICS_DB_PATH, if set, is used verbatim (parent dir created 0700).
//   - otherwise the same kcaddy state dir as caddyops with analytics.duckdb.
func ResolveDefaultPath() (string, error) {
	if p := os.Getenv("KCADDY_ANALYTICS_DB_PATH"); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return "", fmt.Errorf("analytics: create db dir: %w", err)
		}
		return p, nil
	}

	opsPath, err := caddyops.ResolveDefaultPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(opsPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("analytics: create db dir %q: %w", dir, err)
	}
	return filepath.Join(dir, DefaultDBFilename), nil
}

// DefaultCaddyOpsSQLitePath returns the caddyops SQLite path used for ATTACH docs.
func DefaultCaddyOpsSQLitePath() (string, error) {
	return caddyops.ResolveDefaultPath()
}
