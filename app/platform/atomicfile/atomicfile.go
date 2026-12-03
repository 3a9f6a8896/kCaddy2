// Package atomicfile provides atomic file replacement and process-wide keyed
// locks for writers that share one file (mgmt WriteConfig, the scenario store).
// It has zero imports of app/{services,interfaces,core,workers} (platform-no-app).
package atomicfile

import (
	"os"
	"path/filepath"
	"sync"
)

// Write replaces path atomically: unique temp file in the same directory,
// write, fsync, chmod perm, rename. Removes the temp file on any failure.
// Does not create parent directories.
// perm is applied exactly (chmod), ignoring the process umask.
func Write(path string, data []byte, perm os.FileMode) error {
	tmp, err := writeTemp(path, data, perm)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// WriteExclusive creates path atomically and fails with an error matching
// fs.ErrExist when path already exists. It never overwrites.
func WriteExclusive(path string, data []byte, perm os.FileMode) error {
	tmp, err := writeTemp(path, data, perm)
	if err != nil {
		return err
	}
	// The temp name is a second link to the same inode once Link succeeds,
	// so it is removed on success and on failure alike.
	defer func() { _ = os.Remove(tmp) }()
	// link(2) fails with EEXIST instead of replacing, unlike rename(2).
	return os.Link(tmp, path)
}

// writeTemp writes data to a fsynced temp file with mode perm next to path
// and returns its name. On failure the temp file is removed.
func writeTemp(path string, data []byte, perm os.FileMode) (name string, err error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return "", err
	}
	name = f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(name)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return "", err
	}
	if err = f.Sync(); err != nil {
		return "", err
	}
	if err = f.Chmod(perm); err != nil {
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	return name, nil
}

var (
	locksMu sync.Mutex
	// locks holds one RWMutex per key. Entries are never evicted: keys are
	// config file paths, so the map is bounded by the files a process touches.
	locks = map[string]*sync.RWMutex{}
)

func lockFor(key string) *sync.RWMutex {
	locksMu.Lock()
	defer locksMu.Unlock()
	mu, ok := locks[key]
	if !ok {
		mu = &sync.RWMutex{}
		locks[key] = mu
	}
	return mu
}

// Lock takes the exclusive lock for key and returns its unlock func.
// RLock takes the shared lock. Locks are process-wide, keyed by string,
// and NOT reentrant: a goroutine holding Lock(key) must not call Lock(key)
// or RLock(key) again.
// The unlock func releases once; further calls are no-ops.
func Lock(key string) (unlock func()) {
	mu := lockFor(key)
	mu.Lock()
	return sync.OnceFunc(mu.Unlock)
}

// RLock takes the shared lock for key and returns its unlock func. See Lock.
// Callers must not nest: taking RLock(key) while the same goroutine already
// holds RLock(key) can deadlock once a writer is queued between the two.
func RLock(key string) (unlock func()) {
	mu := lockFor(key)
	mu.RLock()
	return sync.OnceFunc(mu.RUnlock)
}

// Key returns the canonical lock key for a file path (absolute, cleaned).
func Key(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return abs
}
