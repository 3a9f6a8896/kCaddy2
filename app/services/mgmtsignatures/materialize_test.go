package mgmtsignatures

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeReload struct {
	mu      sync.Mutex
	calls   int
	forces  []bool
	resp    caddydclient.ReloadResponse
	err     error
	block   chan struct{}
	started chan struct{}
}

func (f *fakeReload) Reload(ctx context.Context, force bool) (caddydclient.ReloadResponse, error) {
	if f.started != nil {
		select {
		case <-f.started:
		default:
			close(f.started)
		}
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return caddydclient.ReloadResponse{}, ctx.Err()
		}
	}
	f.mu.Lock()
	f.calls++
	f.forces = append(f.forces, force)
	f.mu.Unlock()
	return f.resp, f.err
}

func seedBadIP(t *testing.T, svc *Service, cat *MemCatalog, value string) {
	t.Helper()
	now := svc.clock()
	id := uuid.Must(uuid.NewV7())
	_, err := cat.InsertSignature(t.Context(), gen.InsertSignatureParams{
		ID: id, Kind: kindIP, Value: value, Verdict: verdictBad, Mode: modeNotDetect,
		Origin: originIngest, FirstSeenAt: now, LastSeenAt: now, SeenCount: 1, CreatedAt: now, UpdatedAt: now,
	})
	require.NoError(t, err)
}

func TestMaterializer_FirstRunWritesAndReloads_SecondSkips(t *testing.T) {
	t.Parallel()
	cat := NewMemCatalog()
	assets := t.TempDir()
	rel := &fakeReload{resp: caddydclient.ReloadResponse{OK: true, ConfigSHA256: "abc"}}
	svc := New(Deps{
		Catalog: cat, Reloader: rel, AssetsDir: assets, MinInterval: -1,
		Now: func() time.Time { return time.Date(2026, 9, 15, 18, 0, 0, 0, time.UTC) },
	})
	seedBadIP(t, svc, cat, "198.51.100.7")

	st, err := svc.Materialize(t.Context())
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureMaterializeStatusStateOk, st.State)
	rel.mu.Lock()
	assert.Equal(t, 1, rel.calls)
	require.Len(t, rel.forces, 1)
	assert.True(t, rel.forces[0])
	rel.mu.Unlock()

	dir := filepath.Join(assets, "signatures")
	for _, kind := range []string{kindIP, kindUA, kindJA4} {
		p := filepath.Join(dir, kind+".caddy")
		info, err := os.Stat(p)
		require.NoError(t, err, kind)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".*.caddy.*"))
	assert.Empty(t, matches, "temp file never left behind")

	st2, err := svc.Materialize(t.Context())
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureMaterializeStatusStateOk, st2.State)
	require.NotNil(t, st2.LastReload)
	require.NotNil(t, st2.LastReload.Skipped)
	assert.True(t, *st2.LastReload.Skipped)
	rel.mu.Lock()
	assert.Equal(t, 1, rel.calls, "second run must not reload")
	rel.mu.Unlock()
}

func TestMaterializer_ReloadRefusedRestoresPrev(t *testing.T) {
	t.Parallel()
	cat := NewMemCatalog()
	assets := t.TempDir()
	dir := filepath.Join(assets, "signatures")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	before := []byte("expression false\n")
	for _, kind := range []string{kindIP, kindUA, kindJA4} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, kind+".caddy"), before, 0o640))
	}
	rel := &fakeReload{resp: caddydclient.ReloadResponse{OK: false, ErrorSummary: "yaml warnings"}}
	svc := New(Deps{
		Catalog: cat, Reloader: rel, AssetsDir: assets, MinInterval: -1,
		Now: func() time.Time { return time.Date(2026, 9, 15, 18, 0, 0, 0, time.UTC) },
	})
	seedBadIP(t, svc, cat, "198.51.100.7")

	st, err := svc.Materialize(t.Context())
	require.ErrorIs(t, err, ErrReloadRefused)
	assert.Equal(t, api.MgmtSignatureMaterializeStatusStateError, st.State)
	require.NotNil(t, st.LastError)
	assert.Equal(t, "reload_refused", st.LastError.Code)
	got, err := os.ReadFile(filepath.Join(dir, "ip.caddy"))
	require.NoError(t, err)
	assert.Equal(t, before, got)
	assert.Equal(t, sha256Hex(before), st.Kinds.Ip.Sha256)
}

func TestMaterializer_UnreachableRestores(t *testing.T) {
	t.Parallel()
	cat := NewMemCatalog()
	assets := t.TempDir()
	dir := filepath.Join(assets, "signatures")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	before := []byte("expression false\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ip.caddy"), before, 0o640))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ua.caddy"), before, 0o640))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ja4.caddy"), before, 0o640))
	rel := &fakeReload{err: caddydclient.ErrUnreachable}
	svc := New(Deps{
		Catalog: cat, Reloader: rel, AssetsDir: assets, MinInterval: -1,
		Now: func() time.Time { return time.Date(2026, 9, 15, 18, 0, 0, 0, time.UTC) },
	})
	seedBadIP(t, svc, cat, "198.51.100.7")
	st, err := svc.Materialize(t.Context())
	require.ErrorIs(t, err, ErrDaemonUnreachable)
	assert.Equal(t, api.MgmtSignatureMaterializeStatusStateError, st.State)
	require.NotNil(t, st.LastError)
	assert.Equal(t, "daemon_unreachable", st.LastError.Code)
	got, err := os.ReadFile(filepath.Join(dir, "ip.caddy"))
	require.NoError(t, err)
	assert.Equal(t, before, got)
}

func TestMaterializer_ConcurrentRunInProgress(t *testing.T) {
	t.Parallel()
	cat := NewMemCatalog()
	assets := t.TempDir()
	rel := &fakeReload{
		resp:    caddydclient.ReloadResponse{OK: true},
		block:   make(chan struct{}),
		started: make(chan struct{}),
	}
	svc := New(Deps{
		Catalog: cat, Reloader: rel, AssetsDir: assets, MinInterval: -1,
		Now: func() time.Time { return time.Date(2026, 9, 15, 18, 0, 0, 0, time.UTC) },
	})
	seedBadIP(t, svc, cat, "198.51.100.7")
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = svc.Materialize(context.Background())
	}()
	<-rel.started
	_, err := svc.Materialize(t.Context())
	require.ErrorIs(t, err, ErrMaterializeInProgress)
	close(rel.block)
	<-done
}
