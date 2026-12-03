//go:build !duckdb

package globallogger_test

import (
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestList_DefaultBuildReturnsErrNotBuilt(t *testing.T) {
	t.Parallel()
	svc := globallogger.New(globallogger.WithLogDir(filepath.Join(t.TempDir(), "global-logger")))
	res, err := svc.List(t.Context(), globallogger.ListParams{})
	require.ErrorIs(t, err, globallogger.ErrNotBuilt)
	assert.Nil(t, res)
}

func TestGet_DefaultBuildReturnsErrNotBuilt(t *testing.T) {
	t.Parallel()
	svc := globallogger.New(globallogger.WithLogDir(t.TempDir()))
	detail, err := svc.Get(t.Context(), "gl1.x")
	require.ErrorIs(t, err, globallogger.ErrNotBuilt)
	assert.Nil(t, detail)
}

func TestCount_DefaultBuildReturnsErrNotBuilt(t *testing.T) {
	t.Parallel()
	svc := globallogger.New(globallogger.WithLogDir(filepath.Join(t.TempDir(), "global-logger")))
	res, err := svc.Count(t.Context())
	require.ErrorIs(t, err, globallogger.ErrNotBuilt)
	assert.Nil(t, res)
}

func TestDistinctFingerprints_DefaultBuildReturnsErrNotBuilt(t *testing.T) {
	t.Parallel()
	svc := globallogger.New(globallogger.WithLogDir(filepath.Join(t.TempDir(), "global-logger")))
	res, err := svc.DistinctFingerprints(t.Context())
	require.ErrorIs(t, err, globallogger.ErrNotBuilt)
	assert.Nil(t, res)
}
