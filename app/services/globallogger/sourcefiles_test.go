package globallogger_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCountSourceFiles_DualCountsNoDoubleCount(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.jsonl"), []byte("{}\n"), 0o640))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "beta.jsonl"), []byte("{}\n"), 0o640))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.waf.jsonl"), []byte("{}\n"), 0o640))
	// Non-jsonl and rotated siblings must not be counted in either bucket.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o640))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.jsonl.1"), []byte("{}\n"), 0o640))

	sf := globallogger.CountSourceFiles(dir)
	require.NotNil(t, sf)
	assert.True(t, sf.DirectoryExists)
	assert.EqualValues(t, 2, sf.Audit, "alpha.jsonl + beta.jsonl, excludes waf/rotated/non-jsonl")
	assert.EqualValues(t, 1, sf.Waf, "alpha.waf.jsonl counted only once, only in waf")
	assert.EqualValues(t, 3, sf.Total)
	assert.Positive(t, sf.AuditBytes)
	assert.Positive(t, sf.WafBytes)
	assert.NotNil(t, sf.NewestMtime)
	assert.NotNil(t, sf.OldestMtime)
	assert.False(t, sf.ScannedAt.IsZero())
}

func TestCountSourceFiles_MissingDirZerosNotError(t *testing.T) {
	t.Parallel()
	sf := globallogger.CountSourceFiles(filepath.Join(t.TempDir(), "missing", "global-logger"))
	require.NotNil(t, sf)
	assert.False(t, sf.DirectoryExists)
	assert.EqualValues(t, 0, sf.Audit)
	assert.EqualValues(t, 0, sf.Waf)
	assert.EqualValues(t, 0, sf.Total)
}

func TestCountSourceFiles_EmptyPathZeros(t *testing.T) {
	t.Parallel()
	sf := globallogger.CountSourceFiles("")
	require.NotNil(t, sf)
	assert.False(t, sf.DirectoryExists)
	assert.EqualValues(t, 0, sf.Audit)
	assert.EqualValues(t, 0, sf.Waf)
}

func TestCountSourceFiles_SymlinkNeverFollowedOrCounted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink perms differ on windows")
	}
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "real.jsonl"), []byte("{}\n"), 0o640))
	require.NoError(t, os.Symlink(filepath.Join(dir, "real.jsonl"), filepath.Join(dir, "link.jsonl")))

	sf := globallogger.CountSourceFiles(dir)
	require.NotNil(t, sf)
	assert.EqualValues(t, 1, sf.Audit, "symlink must be Lstat-skipped, not followed/counted")
	assert.EqualValues(t, 1, sf.Total)
}

func TestCountSourceFiles_EmptyDirZeroCountsDirectoryExistsTrue(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sf := globallogger.CountSourceFiles(dir)
	require.NotNil(t, sf)
	assert.True(t, sf.DirectoryExists, "existing-but-empty dir reports true with zero counts")
	assert.EqualValues(t, 0, sf.Audit)
	assert.EqualValues(t, 0, sf.Waf)
}
