package agentstore

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultDBFilename is the SQLite file created under the resolved data dir.
const DefaultDBFilename = "agent.db"

// ResolveDefaultPath resolves the default agentstore database path:
//   - $KCADDY_AGENT_DB_PATH, if set, is used verbatim (parent dir created 0700).
//   - otherwise $XDG_STATE_HOME/kcaddy/agent.db.
//   - otherwise $HOME/.local/state/kcaddy/agent.db.
//
// This is deliberately separate from the UDS control-socket path
// ($XDG_RUNTIME_DIR) — agent_state/event_outbox must survive reboots,
// while $XDG_RUNTIME_DIR is typically cleared on them.
func ResolveDefaultPath() (string, error) {
	if p := os.Getenv("KCADDY_AGENT_DB_PATH"); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return "", fmt.Errorf("agentstore: create db dir: %w", err)
		}
		return p, nil
	}

	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("agentstore: resolve home dir: %w", err)
		}
		base = filepath.Join(home, ".local", "state")
	}

	dir := filepath.Join(base, "kcaddy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("agentstore: create db dir %q: %w", dir, err)
	}
	return filepath.Join(dir, DefaultDBFilename), nil
}
