package caddyops

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultDBFilename is the SQLite file under the resolved runtime data dir.
// Distinct from agentstore's agent.db.
const DefaultDBFilename = "caddyops.sqlite"

// ResolveDefaultPath resolves the default caddyops database path:
//   - $KCADDY_OPS_DB_PATH, if set, is used verbatim (parent dir created 0700).
//   - otherwise $XDG_STATE_HOME/kcaddy/caddyops.sqlite.
//   - otherwise $HOME/.local/state/kcaddy/caddyops.sqlite.
//
// Same state dir as agentstore, different filename — never share schemas.
func ResolveDefaultPath() (string, error) {
	if p := os.Getenv("KCADDY_OPS_DB_PATH"); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return "", fmt.Errorf("caddyops: create db dir: %w", err)
		}
		return p, nil
	}

	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("caddyops: resolve home dir: %w", err)
		}
		base = filepath.Join(home, ".local", "state")
	}

	dir := filepath.Join(base, "kcaddy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("caddyops: create db dir %q: %w", dir, err)
	}
	return filepath.Join(dir, DefaultDBFilename), nil
}
