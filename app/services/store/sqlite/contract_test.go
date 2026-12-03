package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/storetest"
)

// TestContractSQLite runs the full behavioral contract suite against a
// file-based SQLite database in a temp dir. No build tag — runs in core CI
// without Docker.
func TestContractSQLite(t *testing.T) {
	ctx := t.Context()

	dbPath := filepath.Join(t.TempDir(), "contract.db")
	dsn := "sqlite://" + dbPath

	require.NoError(t, store.Migrate(ctx, dsn))

	db, err := store.Open(ctx, dsn, 0)
	require.NoError(t, err)
	t.Cleanup(db.Close)

	storetest.RunContract(t, db)
}
