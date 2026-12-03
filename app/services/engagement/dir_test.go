package engagement_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/engagement"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newDirManager builds a Manager rooted under base with the given default config path.
func newDirManager(t *testing.T, base, defaultConfig string) *engagement.Manager {
	t.Helper()
	m, err := engagement.NewManager(engagement.Options{
		StatePath:      filepath.Join(base, "engagements.json"),
		DefaultConfig:  defaultConfig,
		EngagementsDir: filepath.Join(base, "engagements"),
		RunDir:         filepath.Join(base, "run"),
		Executable:     filepath.Join(base, "kcaddy"),
	})
	require.NoError(t, err)
	return m
}

func TestManagerDir_Default(t *testing.T) {
	base := t.TempDir()
	engDir := filepath.Join(base, "engagements")
	cfg := filepath.Join(base, "kcaddy.yaml")
	m := newDirManager(t, base, cfg)

	dir, err := m.Dir("default")
	require.NoError(t, err)

	rel, err := filepath.Rel(engDir, dir)
	require.NoError(t, err)
	assert.False(t, strings.HasPrefix(rel, ".."), "store dir must be inside EngagementsDir, got %q", dir)
	assert.True(t, strings.HasPrefix(filepath.Base(dir), "default-"), "default store dir must be default-<hex>, got %q", dir)
	assert.Len(t, filepath.Base(dir), len("default-")+8)
}

func TestManagerDir_DefaultDistinctPerConfig(t *testing.T) {
	baseA, baseB := t.TempDir(), t.TempDir()
	mA := newDirManager(t, baseA, filepath.Join(baseA, "a.yaml"))
	mB := newDirManager(t, baseB, filepath.Join(baseB, "b.yaml"))

	dirA, err := mA.Dir("default")
	require.NoError(t, err)
	dirB, err := mB.Dir("default")
	require.NoError(t, err)
	assert.NotEqual(t, filepath.Base(dirA), filepath.Base(dirB), "distinct default configs must hash to distinct dirs")
}

func TestManagerDir_CreatedEngagement(t *testing.T) {
	base := t.TempDir()
	engDir := filepath.Join(base, "engagements")
	m := newDirManager(t, base, filepath.Join(base, "kcaddy.yaml"))

	e, err := m.Create("Target")
	require.NoError(t, err)

	dir, err := m.Dir(e.ID)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(engDir, e.ID), dir)
}

func TestManagerDir_RejectsBadIDs(t *testing.T) {
	base := t.TempDir()
	m := newDirManager(t, base, filepath.Join(base, "kcaddy.yaml"))

	for _, id := range []string{"../x", "DEFAULT", "abc", "0123abcd"} {
		_, err := m.Dir(id)
		assert.Error(t, err, "Dir(%q) must error", id)
	}
}
