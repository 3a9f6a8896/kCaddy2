package scenariostore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func trashPaths(t *testing.T) Paths {
	t.Helper()
	base := t.TempDir()
	return Paths{
		Dir:        filepath.Join(base, "store"),
		ConfigPath: filepath.Join(base, "kcaddy.yaml"),
		JailBase:   base,
	}
}

func TestSanitizeStem(t *testing.T) {
	// Disallowed characters (/, space, .) each become "_"; allowed ones survive.
	assert.Equal(t, "a_b__c-d_1", sanitizeStem("a/b .c-d.1"))
	assert.Equal(t, "_", sanitizeStem(""))
	assert.Equal(t, "___", sanitizeStem("/ ."))
	assert.Len(t, sanitizeStem(strings.Repeat("x", 100)), maxTrashStem)
	assert.NotRegexp(t, `[^A-Za-z0-9_-]`, sanitizeStem("weird/..name here"))
}

func TestTrashWrite_SanitisesAndStaysDistinct(t *testing.T) {
	p := trashPaths(t)
	s := &Store{}

	rel, err := s.trashWrite(p, "scenario", "a/b ..c", []byte("payload"))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(rel, ".trash/"), "trash path is relative to the store dir")
	base := filepath.Base(rel)
	assert.NotContains(t, base, "/")
	assert.NotContains(t, base, " ")
	assert.NotContains(t, base, "..")
	assert.Contains(t, base, "-scenario-")

	data, err := os.ReadFile(filepath.Join(p.Dir, rel))
	require.NoError(t, err)
	assert.Equal(t, "payload", string(data))

	// Two writes with the same stem in the same second get distinct names.
	a, err := s.trashWrite(p, "scenario", "dup", []byte("1"))
	require.NoError(t, err)
	b, err := s.trashWrite(p, "scenario", "dup", []byte("2"))
	require.NoError(t, err)
	assert.NotEqual(t, a, b, "the random suffix keeps same-second same-stem writes distinct")
}

func TestTrashMove_PreservesBytesAndUnlinksSource(t *testing.T) {
	p := trashPaths(t)
	s := &Store{}
	require.NoError(t, os.MkdirAll(p.scenariosDir(), 0o700))
	src := p.scenarioPath("victim")
	require.NoError(t, os.WriteFile(src, []byte("keep me"), 0o600))

	rel, err := s.trashMove(p, "scenario", "victim", src)
	require.NoError(t, err)
	assert.NoFileExists(t, src, "source is unlinked after the move")
	moved, err := os.ReadFile(filepath.Join(p.Dir, rel))
	require.NoError(t, err)
	assert.Equal(t, "keep me", string(moved), "trashed bytes are identical")
}
