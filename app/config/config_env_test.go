package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoad_KCADDY_CONFIG(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfgPath, DefaultYAML(), 0o644))

	t.Setenv("KCADDY_CONFIG", cfgPath)
	t.Setenv("DATABASE_URL", "")

	result, err := Load("")
	require.NoError(t, err)
	require.Equal(t, cfgPath, result.Path)
	require.False(t, result.Generated)
}
