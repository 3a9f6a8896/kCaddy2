//go:build adapt

package caddycompile_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdapt_HoneypotImportArgs(t *testing.T) {
	bin := os.Getenv("KCADDY_CADDY_BIN")
	if bin == "" {
		var err error
		bin, err = exec.LookPath("caddy")
		if err != nil {
			t.Skip("caddy not on PATH and KCADDY_CADDY_BIN unset")
		}
	}

	fixture, err := filepath.Abs(filepath.Join("testdata", "adapt", "honeypot"))
	require.NoError(t, err)
	cfg := filepath.Join(fixture, "Caddyfile")

	cmd := exec.Command(bin, "adapt", "--config", cfg, "--adapter", "caddyfile", "--pretty")
	cmd.Dir = fixture
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "caddy adapt: %s", out)

	var parsed any
	require.NoError(t, json.Unmarshal(out, &parsed), "adapt output: %s", out)
	compact, err := json.Marshal(parsed)
	require.NoError(t, err)
	got := string(compact)

	require.Contains(t, got, `"remote_ip":{"ranges":["203.0.113.0/24","198.51.100.7"]}`)
	require.Contains(t, got, `"vars":{"{http.vars.ja4}":["t13d1516h2_8daaf6152771_b0da82dd1658"]}`)

	ua, ok := findJSONStringSlice(parsed, "User-Agent")
	require.True(t, ok, "missing User-Agent header matcher in %s", got)
	require.Equal(t, []string{"HoneypotBadUA/1.0", `quote"inside`, `back\slash`}, ua)

	expr, ok := findJSONString(parsed, "expr")
	require.True(t, ok, "missing expression matcher in %s", got)
	require.Equal(t, "false", expr)
}

func findJSONStringSlice(v any, key string) ([]string, bool) {
	switch t := v.(type) {
	case map[string]any:
		if raw, ok := t[key]; ok {
			if arr, ok := raw.([]any); ok {
				out := make([]string, 0, len(arr))
				for _, item := range arr {
					s, ok := item.(string)
					if !ok {
						return nil, false
					}
					out = append(out, s)
				}
				return out, true
			}
		}
		for _, child := range t {
			if got, ok := findJSONStringSlice(child, key); ok {
				return got, true
			}
		}
	case []any:
		for _, child := range t {
			if got, ok := findJSONStringSlice(child, key); ok {
				return got, true
			}
		}
	}
	return nil, false
}

func findJSONString(v any, key string) (string, bool) {
	switch t := v.(type) {
	case map[string]any:
		if raw, ok := t[key]; ok {
			if s, ok := raw.(string); ok {
				return s, true
			}
		}
		for _, child := range t {
			if got, ok := findJSONString(child, key); ok {
				return got, true
			}
		}
	case []any:
		for _, child := range t {
			if got, ok := findJSONString(child, key); ok {
				return got, true
			}
		}
	}
	return "", false
}
