//go:build !duckdb

package analytics_test

import (
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/analytics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_DefaultBuildReturnsErrNotBuilt(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "analytics.duckdb")
	store, err := analytics.Open(t.Context(), path)
	require.ErrorIs(t, err, analytics.ErrNotBuilt)
	assert.Nil(t, store)
}
