package store_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
)

var migrationVersionRE = regexp.MustCompile(`^(\d+)_`)

// pgOnlyMigrationVersions are kcaddy-mgt Postgres catalog migrations with no
// sqlite counterpart (Adapter stubs; no sqlite catalog tables).
var pgOnlyMigrationVersions = map[string]bool{
	"00015": true,
	"00016": true,
	"00017": true,
	"00018": true,
}

func listMigrationVersions(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err, "read migration dir %s", dir)

	var versions []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".sql" {
			continue
		}
		m := migrationVersionRE.FindStringSubmatch(e.Name())
		require.NotNil(t, m, "migration file %q has no version prefix", e.Name())
		if pgOnlyMigrationVersions[m[1]] {
			continue
		}
		versions = append(versions, m[1])
	}
	sort.Strings(versions)
	return versions
}

// TestMigrationsLockstep asserts pg and sqlite dirs have the same version sequence.
func TestMigrationsLockstep(t *testing.T) {
	t.Parallel()

	pgVersions := listMigrationVersions(t, "migrations/pg")
	sqliteVersions := listMigrationVersions(t, "migrations/sqlite")

	assert.Equal(t, pgVersions, sqliteVersions,
		"migration version sequences differ: pg=%v sqlite=%v", pgVersions, sqliteVersions)
}

// TestOpenSQLiteInMemory verifies Open + Migrate work for SQLite and that the
// returned DB exposes the correct driver/pool metadata.
func TestOpenSQLiteInMemory(t *testing.T) {
	ctx := t.Context()

	// Use a shared-cache named in-memory DB so Migrate and Open see the same schema.
	dsn := "sqlite://file::memory:?cache=shared&_foreign_keys=on"

	require.NoError(t, store.Migrate(ctx, dsn), "migrate in-memory sqlite")

	db, err := store.Open(ctx, dsn, 0)
	require.NoError(t, err)
	defer db.Close()

	assert.Equal(t, "sqlite", db.Driver())
	assert.Nil(t, db.Pool())
	require.NoError(t, db.Ping(ctx))
}
