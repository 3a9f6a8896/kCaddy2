package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestProcessExitCodes builds the real binary and checks the kcaddyctl-era
// exit-code contract (0 ok, 1 validation failure, 2 usage/IO/stub) end to end.
func TestProcessExitCodes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "kcaddy")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	good := filepath.Join(dir, "good.yaml")
	bad := filepath.Join(dir, "bad.yaml")
	require.NoError(t, os.WriteFile(good, []byte("paths:\n  root: /etc/caddy\nhelpers:\n  headers: {}\n  filters: {}\n"), 0o644))
	require.NoError(t, os.WriteFile(bad, []byte("paths:\n  root: relative\nhelpers:\n  headers: {}\n  filters: {}\n"), 0o644))

	cases := []struct {
		name string
		args []string
		code int
	}{
		{"version", []string{"version"}, 0},
		{"help", []string{"--plain", "help"}, 0},
		{"valid", []string{"validate", "--config", good}, 0},
		{"invalid", []string{"validate", "--config", bad}, 1},
		{"missing", []string{"validate", "--config", filepath.Join(dir, "x.yaml")}, 2},
		{"mgmt stub", []string{"mgmt"}, 2},
		{"unknown", []string{"bogus"}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(bin, tc.args...)
			err := cmd.Run()
			got := 0
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				got = ee.ExitCode()
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.code, got)
		})
	}
}
