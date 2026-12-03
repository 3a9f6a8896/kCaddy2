package store_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var pgMigrationNameRE = regexp.MustCompile(`^(\d{5})_.+\.sql$`)

// TestPgMigrationsSequential asserts filenames under migrations/pg are NNNNN_*.sql
// with strictly consecutive versions starting at 00001 and no duplicates.
func TestPgMigrationsSequential(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir("migrations/pg")
	require.NoError(t, err)

	seen := map[int]string{}
	var max int
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".sql" {
			continue
		}
		m := pgMigrationNameRE.FindStringSubmatch(e.Name())
		require.NotNil(t, m, "pg migration %q must match NNNNN_*.sql", e.Name())
		n, err := strconv.Atoi(m[1])
		require.NoError(t, err, e.Name())
		if prev, dup := seen[n]; dup {
			t.Errorf("duplicate goose version %05d: %s and %s", n, prev, e.Name())
			continue
		}
		seen[n] = e.Name()
		if n > max {
			max = n
		}
	}
	require.NotEmpty(t, seen, "migrations/pg must contain goose files")
	for i := 1; i <= max; i++ {
		_, ok := seen[i]
		assert.True(t, ok, "missing goose version %05d (sequence must be strictly +1)", i)
	}
}
