package mgmt_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockCaddy struct {
	status caddydclient.StatusResponse
}

func (m *mockCaddy) Status(context.Context) (caddydclient.StatusResponse, error) {
	return m.status, nil
}
func (m *mockCaddy) Reload(context.Context, bool) (caddydclient.ReloadResponse, error) {
	return caddydclient.ReloadResponse{}, nil
}
func (m *mockCaddy) Restart(context.Context, int64) (caddydclient.ReloadResponse, error) {
	return caddydclient.ReloadResponse{}, nil
}
func (m *mockCaddy) Stop(context.Context, int64) (caddydclient.StopResponse, error) {
	return caddydclient.StopResponse{}, nil
}
func (m *mockCaddy) Start(context.Context) (caddydclient.ReloadResponse, error) {
	return caddydclient.ReloadResponse{}, nil
}
func (m *mockCaddy) Processes(context.Context) (caddydclient.ProcessList, error) {
	return caddydclient.ProcessList{KcaddydReachable: true}, nil
}

func newConfigSvc(t *testing.T, root string, caddy mgmt.CaddyDaemon) (*mgmt.Service, string) {
	t.Helper()
	dir := t.TempDir()
	if root == "" {
		root = dir
	}
	t.Setenv("KCADDY_ROOT", root)
	cfgPath := filepath.Join(dir, "kcaddy.yaml")
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, caddy)
	require.NoError(t, err)
	return svc, cfgPath
}

func minimalYAML(root string) string {
	return `paths:
  root: ` + root + `
  www: www
helpers:
  headers:
    default:
      set:
        - "Server: nginx"
  filters:
    block_bots:
      type: blacklist
      kind: ua
      list:
        - "curl"
  matchers: {}
`
}

func TestReadConfig_missingFile(t *testing.T) {
	svc, _ := newConfigSvc(t, t.TempDir(), nil)
	doc, err := svc.ReadConfig(context.Background())
	require.NoError(t, err)
	require.NotNil(t, doc.Exists)
	assert.False(t, *doc.Exists)
	assert.Empty(t, doc.Content)
}

func TestReadConfig_presentPendingReload(t *testing.T) {
	root := t.TempDir()
	content := minimalYAML(root)
	svc, cfgPath := newConfigSvc(t, root, &mockCaddy{status: caddydclient.StatusResponse{ConfigSHA256: "deadbeef"}})
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	doc, err := svc.ReadConfig(context.Background())
	require.NoError(t, err)
	require.NotNil(t, doc.Exists)
	assert.True(t, *doc.Exists)
	require.NotNil(t, doc.PendingReload)
	assert.True(t, *doc.PendingReload)
}

func TestWriteConfig_ifMatchRequired(t *testing.T) {
	root := t.TempDir()
	content := minimalYAML(root)
	svc, cfgPath := newConfigSvc(t, root, nil)
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	_, err := svc.WriteConfig(context.Background(), content+"\n", nil)
	assert.ErrorIs(t, err, mgmt.ErrConfigConflict)

	sha := "not-a-match"
	_, err = svc.WriteConfig(context.Background(), content+"\n", &sha)
	assert.ErrorIs(t, err, mgmt.ErrConfigConflict)
}

func TestWriteConfig_matchAndMismatch(t *testing.T) {
	root := t.TempDir()
	content := minimalYAML(root)
	svc, cfgPath := newConfigSvc(t, root, nil)
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	read, err := svc.ReadConfig(context.Background())
	require.NoError(t, err)
	require.NotNil(t, read.Sha256)

	updated := content + "# touch\n"
	out, err := svc.WriteConfig(context.Background(), updated, read.Sha256)
	require.NoError(t, err)
	require.NotNil(t, out.Sha256)
	assert.NotEqual(t, *read.Sha256, *out.Sha256)

	stale := *read.Sha256
	_, err = svc.WriteConfig(context.Background(), updated, &stale)
	assert.ErrorIs(t, err, mgmt.ErrConfigConflict)
}

func TestWriteConfig_rejectsOutOfJailRoot(t *testing.T) {
	root := t.TempDir()
	svc, _ := newConfigSvc(t, root, nil)
	bad := `paths:
  root: /tmp/outside-jail
  www: www
helpers:
  headers:
    default:
      set:
        - "Server: nginx"
  filters:
    block_bots:
      type: blacklist
      kind: ua
      list:
        - "curl"
  matchers: {}
`
	_, err := svc.WriteConfig(context.Background(), bad, nil)
	assert.ErrorIs(t, err, mgmt.ErrConfigInvalid)
}

func TestValidateConfig_bodyAndDisk(t *testing.T) {
	root := t.TempDir()
	content := minimalYAML(root)
	svc, cfgPath := newConfigSvc(t, root, nil)
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	body := content
	res, err := svc.ValidateConfig(context.Background(), &body)
	require.NoError(t, err)
	assert.True(t, res.Valid)

	res, err = svc.ValidateConfig(context.Background(), nil)
	require.NoError(t, err)
	assert.True(t, res.Valid)
}

// configTempFiles lists the *.tmp entries a config write may leave next to cfgPath.
func configTempFiles(t *testing.T, cfgPath string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(cfgPath))
	require.NoError(t, err)
	var out []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			out = append(out, e.Name())
		}
	}
	return out
}

// Two saves that read the same sha must not both win. Each call goes through
// its own ForEngagement view, as each HTTP request does, so only a
// process-wide lock can serialise them.
func TestWriteConfig_concurrentSameIfMatchYieldsOneConflict(t *testing.T) {
	root := t.TempDir()
	base := minimalYAML(root)
	svc, cfgPath := newConfigSvc(t, root, nil)
	ctx := context.Background()

	const rounds = 100
	for round := range rounds {
		require.NoError(t, os.WriteFile(cfgPath, []byte(base), 0o600))
		read, err := svc.ReadConfig(ctx)
		require.NoError(t, err)
		require.NotNil(t, read.Sha256)

		contents := [2]string{base + "# save a\n", base + "# save b\n"}
		var errs [2]error
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range contents {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sha := *read.Sha256
				view := svc.ForEngagement(cfgPath, nil)
				<-start
				_, errs[i] = view.WriteConfig(ctx, contents[i], &sha)
			}()
		}
		close(start)
		wg.Wait()

		winner, wins, conflicts := -1, 0, 0
		for i, err := range errs {
			switch {
			case err == nil:
				winner, wins = i, wins+1
			case errors.Is(err, mgmt.ErrConfigConflict):
				conflicts++
			default:
				require.NoError(t, err, "round %d save %d", round, i)
			}
		}
		require.Equal(t, 1, wins, "round %d: exactly one save must succeed", round)
		require.Equal(t, 1, conflicts, "round %d: the other save must conflict", round)
		got, err := os.ReadFile(cfgPath)
		require.NoError(t, err)
		require.Equal(t, contents[winner], string(got), "round %d", round)
	}
	assert.Empty(t, configTempFiles(t, cfgPath))
}

// WriteConfig and a store-style writer share the lock for one kcaddy.yaml.
// Neither may deadlock the other, and a reader never sees a partial file.
func TestWriteConfig_interleavedWithStoreWriterNoDeadlock(t *testing.T) {
	root := t.TempDir()
	base := minimalYAML(root)
	svc, cfgPath := newConfigSvc(t, root, nil)
	require.NoError(t, os.WriteFile(cfgPath, []byte(base), 0o600))
	ctx := context.Background()

	const iterations = 200
	mgmtContent := func(i int) string { return fmt.Sprintf("%s# mgmt %d\n", base, i) }
	storeContent := func(i int) string { return fmt.Sprintf("%s# store %d\n", base, i) }
	written := map[string]bool{base: true} // read-only once the writers start
	for i := range iterations {
		written[mgmtContent(i)] = true
		written[storeContent(i)] = true
	}
	checkFile := func(who string, i int) error {
		got, err := os.ReadFile(cfgPath)
		if err != nil {
			return fmt.Errorf("%s iteration %d: read: %w", who, i, err)
		}
		if !written[string(got)] {
			return fmt.Errorf("%s iteration %d: file is not one complete written content (%d bytes)", who, i, len(got))
		}
		return nil
	}

	var mgmtWins, mgmtConflicts int // read only once the writers are done
	mgmtWrite := func(i int) error {
		view := svc.ForEngagement(cfgPath, nil)
		read, err := view.ReadConfig(ctx)
		if err != nil {
			return fmt.Errorf("mgmt iteration %d: ReadConfig: %w", i, err)
		}
		if read.Sha256 == nil {
			return fmt.Errorf("mgmt iteration %d: config file is missing", i)
		}
		_, err = view.WriteConfig(ctx, mgmtContent(i), read.Sha256)
		switch {
		case err == nil:
			mgmtWins++
		case errors.Is(err, mgmt.ErrConfigConflict):
			mgmtConflicts++ // the store writer got in between read and write
		default:
			return fmt.Errorf("mgmt iteration %d: WriteConfig: %w", i, err)
		}
		return checkFile("mgmt", i)
	}
	storeWrite := func(i int) error {
		unlock := atomicfile.Lock(atomicfile.Key(cfgPath))
		err := atomicfile.Write(cfgPath, []byte(storeContent(i)), 0o600)
		unlock()
		if err != nil {
			return fmt.Errorf("store iteration %d: Write: %w", i, err)
		}
		return checkFile("store", i)
	}

	// The writers never touch t: after a detected deadlock they are still
	// blocked when the test returns. Each reports at most one error through
	// errs and counts its completed iterations in progress.
	var progress atomic.Int64
	errs := make(chan error, 2)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, write := range []func(int) error{mgmtWrite, storeWrite} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range iterations {
				select {
				case <-stop:
					return
				default:
				}
				if err := write(i); err != nil {
					errs <- err
					return
				}
				progress.Add(1)
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	// Deadlock detector: fail only after 5s without one completed iteration.
	// The run is fsync-bound, so its total duration depends on machine load.
	const stall = 5 * time.Second
	last, lastChange := progress.Load(), time.Now()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	finished, stalled := false, false
	for !finished && !stalled {
		select {
		case <-done:
			finished = true
		case <-tick.C:
			if now := progress.Load(); now != last {
				last, lastChange = now, time.Now()
			} else if time.Since(lastChange) >= stall {
				stalled = true
			}
		}
	}

	for len(errs) > 0 { // errs stays open: a blocked writer may still send later
		t.Error(<-errs)
	}
	if stalled {
		close(stop) // a writer that is slow rather than blocked leaves at its next iteration
		t.Fatalf("no writer progress for %s after %d of %d iterations: deadlock between WriteConfig and the store writer",
			stall, last, 2*iterations)
	}
	assert.Equal(t, int64(2*iterations), progress.Load())
	assert.Equal(t, iterations, mgmtWins+mgmtConflicts)
	t.Logf("WriteConfig outcomes: %d written, %d conflicts", mgmtWins, mgmtConflicts)
	assert.NoError(t, checkFile("final", iterations))
	assert.Empty(t, configTempFiles(t, cfgPath))
}
