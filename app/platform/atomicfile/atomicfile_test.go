package atomicfile_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// entryNames lists every entry of dir, hidden ones included.
func entryNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// tempFiles lists the *.tmp entries an atomic write may leave in dir.
func tempFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, name := range entryNames(t, dir) {
		if strings.HasSuffix(name, ".tmp") {
			out = append(out, name)
		}
	}
	return out
}

func TestWrite_createsThenReplaces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kcaddy.yaml")

	require.NoError(t, atomicfile.Write(path, []byte("first"), 0o600))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "first", string(got))

	require.NoError(t, atomicfile.Write(path, []byte("second"), 0o640))
	got, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "second", string(got))

	// perm is applied exactly, independent of the process umask.
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	assert.Equal(t, []string{"kcaddy.yaml"}, entryNames(t, dir))
}

func TestWrite_doesNotCreateParentDirs(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")

	err := atomicfile.Write(filepath.Join(missing, "kcaddy.yaml"), []byte("x"), 0o600)
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.NoDirExists(t, missing)
	assert.Empty(t, entryNames(t, dir))
}

func TestWrite_concurrentWritersLeaveOneCompleteContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kcaddy.yaml")

	const writers = 50
	contents := make([]string, writers)
	for i := range contents {
		// Distinct, and long enough that a torn or interleaved write would show.
		contents[i] = strings.Repeat(fmt.Sprintf("writer-%02d\n", i), 4096)
	}

	start := make(chan struct{})
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = atomicfile.Write(path, []byte(contents[i]), 0o600)
		}()
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		require.NoError(t, err, "writer %d", i)
	}
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	matches := 0
	for _, c := range contents {
		if string(got) == c {
			matches++
		}
	}
	assert.Equal(t, 1, matches, "file must equal exactly one of the written contents")
	assert.Empty(t, tempFiles(t, dir))
	assert.Equal(t, []string{"kcaddy.yaml"}, entryNames(t, dir))
}

func TestWriteExclusive_createsNewPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scenario.yaml")

	require.NoError(t, atomicfile.WriteExclusive(path, []byte("fresh"), 0o600))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "fresh", string(got))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.Equal(t, []string{"scenario.yaml"}, entryNames(t, dir))
}

func TestWriteExclusive_existingPathIsErrExistAndUnchanged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scenario.yaml")
	require.NoError(t, os.WriteFile(path, []byte("original"), 0o600))

	err := atomicfile.WriteExclusive(path, []byte("intruder"), 0o600)
	require.Error(t, err)
	assert.True(t, errors.Is(err, fs.ErrExist), "want fs.ErrExist, got %v", err)

	got, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, "original", string(got))
	assert.Equal(t, []string{"scenario.yaml"}, entryNames(t, dir))
}

func TestWriteExclusive_concurrentCallsYieldOneSuccess(t *testing.T) {
	dir := t.TempDir()

	const rounds = 50
	for round := range rounds {
		path := filepath.Join(dir, fmt.Sprintf("scenario-%02d.yaml", round))
		contents := [2]string{"alpha", "bravo"}
		var errs [2]error
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range contents {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = atomicfile.WriteExclusive(path, []byte(contents[i]), 0o600)
			}()
		}
		close(start)
		wg.Wait()

		winner, wins := -1, 0
		for i, err := range errs {
			if err == nil {
				winner, wins = i, wins+1
				continue
			}
			require.ErrorIs(t, err, fs.ErrExist, "round %d call %d", round, i)
		}
		require.Equal(t, 1, wins, "round %d: exactly one WriteExclusive must succeed", round)
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, contents[winner], string(got), "round %d", round)
	}
	assert.Empty(t, tempFiles(t, dir))
	assert.Len(t, entryNames(t, dir), rounds)
}

func TestWrite_failureLeavesNoTempFile(t *testing.T) {
	// The temp file is fully written before the rename is attempted, so a
	// rename that cannot succeed exercises the cleanup path.
	t.Run("rename onto a directory", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "kcaddy.yaml")
		require.NoError(t, os.Mkdir(target, 0o700))

		require.Error(t, atomicfile.Write(target, []byte("x"), 0o600))
		assert.Equal(t, []string{"kcaddy.yaml"}, entryNames(t, dir))
		assert.DirExists(t, target)
	})

	t.Run("read-only directory", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory permissions")
		}
		dir := t.TempDir()
		path := filepath.Join(dir, "kcaddy.yaml")
		require.NoError(t, os.WriteFile(path, []byte("original"), 0o600))
		require.NoError(t, os.Chmod(dir, 0o500))
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

		require.Error(t, atomicfile.Write(path, []byte("x"), 0o600))
		require.Error(t, atomicfile.WriteExclusive(filepath.Join(dir, "new.yaml"), []byte("x"), 0o600))

		assert.Equal(t, []string{"kcaddy.yaml"}, entryNames(t, dir))
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "original", string(got))
	})
}

func TestRLock_holdersRunConcurrentlyAndLockWaits(t *testing.T) {
	key := atomicfile.Key(filepath.Join(t.TempDir(), "kcaddy.yaml"))

	const readers = 3
	held := make(chan struct{}, readers)
	release := make(chan struct{})
	releaseReaders := sync.OnceFunc(func() { close(release) })
	defer releaseReaders()

	var wg sync.WaitGroup
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := atomicfile.RLock(key)
			defer unlock()
			held <- struct{}{}
			<-release
		}()
	}
	// Every reader reports in while all the others still hold the lock.
	for i := range readers {
		select {
		case <-held:
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d of %d RLock holders ran concurrently", i, readers)
		}
	}

	var readersReleased atomic.Bool
	var lockedEarly atomic.Bool
	locked := make(chan struct{})
	go func() {
		unlock := atomicfile.Lock(key)
		lockedEarly.Store(!readersReleased.Load())
		close(locked)
		unlock()
	}()

	select {
	case <-locked:
		t.Fatal("Lock acquired while RLock holders were active")
	case <-time.After(100 * time.Millisecond):
	}

	readersReleased.Store(true)
	releaseReaders()
	select {
	case <-locked:
	case <-time.After(2 * time.Second):
		t.Fatal("Lock not acquired after RLock holders released")
	}
	assert.False(t, lockedEarly.Load(), "Lock must wait for every RLock holder")
	wg.Wait()
}

func TestLock_isExclusivePerKey(t *testing.T) {
	key := atomicfile.Key(filepath.Join(t.TempDir(), "kcaddy.yaml"))

	const goroutines, iterations = 8, 500
	counter := 0 // deliberately unsynchronised: the race detector guards it
	var wg sync.WaitGroup
	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range iterations {
				unlock := atomicfile.Lock(key)
				counter++
				unlock()
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, goroutines*iterations, counter)
}

func TestUnlock_secondCallIsHarmless(t *testing.T) {
	for name, take := range map[string]func(string) func(){
		"Lock":  atomicfile.Lock,
		"RLock": atomicfile.RLock,
	} {
		t.Run(name, func(t *testing.T) {
			key := atomicfile.Key(filepath.Join(t.TempDir(), "kcaddy.yaml"))
			stale := take(key)
			stale()

			// A later holder owns the lock now. Calling the first holder's
			// unlock func again must neither crash nor release that hold.
			release := take(key)
			stale()

			acquired := make(chan struct{})
			go func() {
				unlock := atomicfile.Lock(key)
				close(acquired)
				unlock()
			}()
			select {
			case <-acquired:
				t.Fatal("second unlock call released a later holder's lock")
			case <-time.After(100 * time.Millisecond):
			}

			release()
			select {
			case <-acquired:
			case <-time.After(2 * time.Second):
				t.Fatal("lock still held after its holder released it")
			}
		})
	}
}

func TestLock_keysAreIndependent(t *testing.T) {
	dir := t.TempDir()
	unlockA := atomicfile.Lock(atomicfile.Key(filepath.Join(dir, "a.yaml")))
	defer unlockA()

	acquired := make(chan struct{})
	go func() {
		unlock := atomicfile.Lock(atomicfile.Key(filepath.Join(dir, "b.yaml")))
		unlock()
		close(acquired)
	}()
	select {
	case <-acquired:
	case <-time.After(2 * time.Second):
		t.Fatal("Lock on one key blocked Lock on another key")
	}
}

func TestKey_isAbsoluteAndCanonical(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)
	want := filepath.Join(cwd, "engagements", "kcaddy.yaml")

	assert.Equal(t, want, atomicfile.Key("engagements/kcaddy.yaml"))
	assert.Equal(t, want, atomicfile.Key("./engagements/../engagements//kcaddy.yaml"))
	assert.Equal(t, want, atomicfile.Key(want))
	assert.Equal(t, "/srv/kcaddy.yaml", atomicfile.Key("/srv/x/../kcaddy.yaml"))
}
