package engagement_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/engagement"
	"github.com/stretchr/testify/require"
)

// shortDir keeps unix socket paths under the sun_path limit regardless of TMPDIR.
func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("/tmp", "e")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	return d
}

// fakeDaemon serves GET /local/v1/status on a unix socket, like kcaddyd.
func fakeDaemon(t *testing.T, configPath string, pid int) string {
	t.Helper()
	sock := filepath.Join(shortDir(t), "d.sock")
	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "running", "config_path": configPath, "kcaddyd_pid": pid})
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

func newManager(t *testing.T) (*engagement.Manager, string) {
	t.Helper()
	dir := shortDir(t)
	def := filepath.Join(dir, "default.yaml")
	require.NoError(t, os.WriteFile(def, []byte("paths: {root: x}\n"), 0o600))
	m, err := engagement.NewManager(engagement.Options{
		StatePath:      filepath.Join(dir, "engagements.json"),
		DefaultConfig:  def,
		EngagementsDir: filepath.Join(dir, "engagements"),
		RunDir:         filepath.Join(dir, "run"),
		Executable:     "/bin/false",
	})
	require.NoError(t, err)
	return m, dir
}

func TestDefaultEngagementAndPersistence(t *testing.T) {
	m, dir := newManager(t)
	ctx := context.Background()
	list := m.List(ctx)
	require.Len(t, list, 1)
	require.Equal(t, engagement.DefaultID, list[0].ID)

	e, err := m.Create("  Red team  ")
	require.NoError(t, err)
	require.Equal(t, "Red team", e.Name)
	cfg, err := os.ReadFile(e.ConfigPath)
	require.NoError(t, err)
	require.Contains(t, string(cfg), "paths:")

	_, err = m.Rename(e.ID, "Blue")
	require.NoError(t, err)
	_, err = m.Create("")
	require.ErrorIs(t, err, engagement.ErrInvalidName)

	// Reload from disk: both engagements and the rename survive; default config path is refreshed.
	m2, err := engagement.NewManager(engagement.Options{
		StatePath:      filepath.Join(dir, "engagements.json"),
		DefaultConfig:  "/new/kcaddy.yaml",
		EngagementsDir: filepath.Join(dir, "engagements"),
		RunDir:         filepath.Join(dir, "run"),
		Executable:     "/bin/false",
	})
	require.NoError(t, err)
	list = m2.List(ctx)
	require.Len(t, list, 2)
	require.Equal(t, "/new/kcaddy.yaml", list[0].ConfigPath)
	require.Equal(t, "Blue", list[1].Name)
}

func TestAttachEnforcesOneProcessPerEngagementAndOneEngagementPerDaemon(t *testing.T) {
	m, _ := newManager(t)
	ctx := context.Background()
	a, err := m.Create("a")
	require.NoError(t, err)
	b, err := m.Create("b")
	require.NoError(t, err)

	sockA := fakeDaemon(t, a.ConfigPath, 4242)
	v, err := m.Attach(ctx, a.ID, sockA)
	require.NoError(t, err)
	require.NotNil(t, v.Process)
	require.True(t, v.Process.Reachable)
	require.Equal(t, engagement.ModeAttached, v.Process.Mode)

	// Same engagement cannot take a second live process.
	_, err = m.Attach(ctx, a.ID, fakeDaemon(t, a.ConfigPath, 1))
	require.ErrorIs(t, err, engagement.ErrHasProcess)

	// A daemon running another engagement's config is rejected.
	_, err = m.Attach(ctx, b.ID, sockA)
	require.ErrorIs(t, err, engagement.ErrConfigMismatch)

	// Same daemon (same kcaddyd pid, via a second socket) cannot join a second engagement.
	sockDup := fakeDaemon(t, b.ConfigPath, 4242)
	_, err = m.Attach(ctx, b.ID, sockDup)
	require.ErrorIs(t, err, engagement.ErrSocketTaken)

	// Unreachable socket.
	_, err = m.Attach(ctx, b.ID, filepath.Join(shortDir(t), "none.sock"))
	require.ErrorIs(t, err, engagement.ErrUnreachable)
}

func TestKillDetachesAttachedWithoutSignalling(t *testing.T) {
	m, _ := newManager(t)
	ctx := context.Background()
	e, err := m.Create("a")
	require.NoError(t, err)
	// pid 1 must never be signalled: attached daemons are detached only.
	_, err = m.Attach(ctx, e.ID, fakeDaemon(t, e.ConfigPath, 1))
	require.NoError(t, err)

	v, action, err := m.Kill(ctx, e.ID)
	require.NoError(t, err)
	require.Equal(t, "detached", action)
	require.Nil(t, v.Process)

	_, _, err = m.Kill(ctx, e.ID)
	require.ErrorIs(t, err, engagement.ErrNoProcess)
}

func TestSpawnFailureLeavesNoProcessLink(t *testing.T) {
	m, _ := newManager(t)
	e, err := m.Create("a")
	require.NoError(t, err)
	_, err = m.Spawn(context.Background(), e.ID, "/bin/false") // /bin/false exits immediately
	require.ErrorIs(t, err, engagement.ErrSpawnFailed)
	v, err := m.Get(context.Background(), e.ID)
	require.NoError(t, err)
	require.Nil(t, v.Process)
}
