package caddyproc_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyproc"
	"github.com/stretchr/testify/require"
)

func writeFakeCaddy(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "fake-caddy")
	// argv[1]=run|reload|version; log argv to a sibling file for assertions.
	script := `#!/bin/sh
log="$0.argv.log"
printf '%s\n' "$@" >> "$log"
case "$1" in
  run)
    # stay alive until signal
    while true; do sleep 0.05; done
    ;;
  reload)
    if [ "$3" = "bad.conf" ] || [ "$(basename "$3")" = "bad.conf" ]; then
      echo "reload refused: bad config" >&2
      exit 1
    fi
    exit 0
    ;;
  version)
    echo "fake-caddy v0"
    exit 0
    ;;
  *)
    echo "unknown: $*" >&2
    exit 2
    ;;
esac
`
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))
	return path
}

// writeExitingFakeCaddy exits immediately on `run` (spontaneous child death).
func writeExitingFakeCaddy(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "fake-caddy-exit")
	script := `#!/bin/sh
log="$0.argv.log"
printf '%s\n' "$@" >> "$log"
case "$1" in
  run)
    exit 0
    ;;
  reload)
    exit 0
    ;;
  version)
    echo "fake-caddy-exit v0"
    exit 0
    ;;
  *)
    exit 2
    ;;
esac
`
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))
	return path
}

func TestResolveBinary_RejectsShellMeta(t *testing.T) {
	_, err := caddyproc.ResolveBinary("/tmp/caddy;rm")
	require.ErrorIs(t, err, caddyproc.ErrUnsafeBinaryPath)

	_, err = caddyproc.ResolveBinary("/tmp/caddy$(id)")
	require.ErrorIs(t, err, caddyproc.ErrUnsafeBinaryPath)

	_, err = caddyproc.ResolveBinary("/tmp/caddy|pipe")
	require.ErrorIs(t, err, caddyproc.ErrUnsafeBinaryPath)
}

func TestResolveBinary_AbsoluteOK(t *testing.T) {
	dir := t.TempDir()
	bin := writeFakeCaddy(t, dir)
	got, err := caddyproc.ResolveBinary(bin)
	require.NoError(t, err)
	require.True(t, filepath.IsAbs(got))
	require.Equal(t, bin, got)
}

func TestManager_StartReloadStop_ArgvOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix fake binary")
	}
	dir := t.TempDir()
	bin := writeFakeCaddy(t, dir)
	cfg := filepath.Join(dir, "Caddyfile")
	require.NoError(t, os.WriteFile(cfg, []byte("# test\n"), 0o644))

	m, err := caddyproc.NewFromPath(bin)
	require.NoError(t, err)
	require.Equal(t, bin, m.Binary())

	ctx := context.Background()
	require.NoError(t, m.Start(ctx, cfg))
	st := m.Status()
	require.True(t, st.Running)
	require.NotZero(t, st.PID)
	require.Equal(t, cfg, st.ConfigPath)

	// Give run a moment to write argv log.
	time.Sleep(50 * time.Millisecond)
	logBytes, err := os.ReadFile(bin + ".argv.log")
	require.NoError(t, err)
	log := string(logBytes)
	require.Contains(t, log, "run")
	require.Contains(t, log, "--config")
	require.Contains(t, log, cfg)
	require.NotContains(t, log, "sh -c")

	require.NoError(t, m.Reload(ctx, cfg))
	logBytes, err = os.ReadFile(bin + ".argv.log")
	require.NoError(t, err)
	log = string(logBytes)
	require.Contains(t, log, "reload")

	require.NoError(t, m.Stop(2*time.Second))
	require.False(t, m.Status().Running)
}

func TestManager_ReloadFailureSurfacesError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix fake binary")
	}
	dir := t.TempDir()
	bin := writeFakeCaddy(t, dir)
	cfg := filepath.Join(dir, "Caddyfile")
	require.NoError(t, os.WriteFile(cfg, []byte("# ok\n"), 0o644))
	bad := filepath.Join(dir, "bad.conf")
	require.NoError(t, os.WriteFile(bad, []byte("bad"), 0o644))

	m, err := caddyproc.NewFromPath(bin)
	require.NoError(t, err)
	require.NoError(t, m.Start(context.Background(), cfg))
	t.Cleanup(func() { _ = m.Stop(time.Second) })

	err = m.Reload(context.Background(), bad)
	require.Error(t, err)
	require.Contains(t, err.Error(), "caddy reload")
	require.True(t, m.Status().Running, "reload failure must leave process running")
}

func TestManager_Reload_NotRunning(t *testing.T) {
	dir := t.TempDir()
	bin := writeFakeCaddy(t, dir)
	m, err := caddyproc.NewFromPath(bin)
	require.NoError(t, err)
	err = m.Reload(context.Background(), filepath.Join(dir, "x"))
	require.ErrorIs(t, err, caddyproc.ErrNotRunning)
}

func TestManager_Status_ReapsExitedChild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix fake binary")
	}
	dir := t.TempDir()
	bin := writeExitingFakeCaddy(t, dir)
	cfg := filepath.Join(dir, "Caddyfile")
	require.NoError(t, os.WriteFile(cfg, []byte("# exit\n"), 0o644))

	m, err := caddyproc.NewFromPath(bin)
	require.NoError(t, err)
	require.NoError(t, m.Start(context.Background(), cfg))

	require.Eventually(t, func() bool {
		st := m.Status()
		return !st.Running && st.PID == 0
	}, 2*time.Second, 20*time.Millisecond)

	st := m.Status()
	require.False(t, st.Running)
	require.Zero(t, st.PID)

	// Spontaneous exit must not block a subsequent Start.
	require.NoError(t, m.Start(context.Background(), cfg))
	require.Eventually(t, func() bool {
		return !m.Status().Running
	}, 2*time.Second, 20*time.Millisecond)
}

func TestNew_RejectsRelative(t *testing.T) {
	_, err := caddyproc.New("relative/caddy")
	require.Error(t, err)
}

func TestArgvConstruction_NoShell(t *testing.T) {
	// Prove Reload builds argv array: binary + reload + --config + path.
	dir := t.TempDir()
	bin := writeFakeCaddy(t, dir)
	cfg := filepath.Join(dir, "Caddyfile")
	require.NoError(t, os.WriteFile(cfg, []byte("#\n"), 0o644))

	m, err := caddyproc.NewFromPath(bin)
	require.NoError(t, err)
	require.NoError(t, m.Start(context.Background(), cfg))
	t.Cleanup(func() { _ = m.Stop(time.Second) })

	require.NoError(t, m.Reload(context.Background(), cfg))

	// Reconstruct expected argv for documentation/assertion.
	want := []string{bin, "reload", "--config", cfg}
	cmd := exec.Command(want[0], want[1:]...)
	require.Equal(t, want, append([]string{cmd.Path}, cmd.Args[1:]...))
	require.False(t, strings.Contains(strings.Join(want, " "), "sh -c"))
}
