package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// ResolveHome returns the kcaddy install home: $KCADDY_HOME (absolute, existing dir),
// else the parent of the executable's real dir when that dir is "bin" with a sibling
// "config/", else "" (legacy cwd-relative behaviour).
func ResolveHome() (string, error) {
	if h := os.Getenv("KCADDY_HOME"); h != "" {
		if !filepath.IsAbs(h) {
			return "", fmt.Errorf("KCADDY_HOME must be an absolute path: %q", h)
		}
		if st, err := os.Stat(h); err != nil || !st.IsDir() {
			return "", fmt.Errorf("KCADDY_HOME is not an existing directory: %q", h)
		}
		return h, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", nil //nolint:nilerr // heuristic miss falls back silently
	}
	return homeFromExecutable(exe), nil
}

func homeFromExecutable(exe string) string {
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(real)
	if filepath.Base(dir) != "bin" {
		return ""
	}
	home := filepath.Dir(dir)
	if st, err := os.Stat(filepath.Join(home, "config")); err != nil || !st.IsDir() {
		return ""
	}
	return home
}

// InitHome resolves the home, exports KCADDY_HOME, loads config/.env (process env wins)
// and defaults KCADDY_ROOT / KCADDY_AGENT_DB_PATH / KCADDY_OPS_DB_PATH to <home>/data
// when unset. No-op when no home resolves. warn receives value-free diagnostics.
func InitHome(warn func(string)) error {
	home, err := ResolveHome()
	if err != nil || home == "" {
		return err
	}
	if err := os.Setenv("KCADDY_HOME", home); err != nil {
		return err
	}
	if err := LoadDotenv(filepath.Join(home, "config", ".env"), warn); err != nil {
		return err
	}
	data := filepath.Join(home, "data")
	for k, v := range map[string]string{
		"KCADDY_ROOT":          data,
		"KCADDY_AGENT_DB_PATH": filepath.Join(data, "agent.db"),
		"KCADDY_OPS_DB_PATH":   filepath.Join(data, "caddyops.sqlite"),
	} {
		if os.Getenv(k) == "" {
			if err := os.Setenv(k, v); err != nil {
				return err
			}
		}
	}
	return nil
}
