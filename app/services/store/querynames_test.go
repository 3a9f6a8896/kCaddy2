package store_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// queryNameRE extracts -- name: <Name> from a .sql file line.
var queryNameRE = regexp.MustCompile(`--\s*name:\s*(\w+)`)

// pgOnlyQueryFiles are kcaddy-mgt Postgres catalog queries. SQLite Adapter
// stubs the generated Querier methods instead of duplicating SQL (mgmt_logs,
// signatures).
var pgOnlyQueryFiles = map[string]bool{
	"mgmt_logs.sql":  true,
	"signatures.sql": true,
}

func collectQueryNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err, "read query dir %s", dir)

	seen := make(map[string]bool)
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".sql" {
			continue
		}
		if pgOnlyQueryFiles[e.Name()] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		require.NoError(t, err, "read %s", e.Name())
		for _, m := range queryNameRE.FindAllSubmatch(data, -1) {
			seen[string(m[1])] = true
		}
	}

	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// TestQueryNameParity fails if the set of query names defined in queries/pg/
// and queries/sqlite/ differ. This is the R7/P7 asymmetry gate — every new
// query must land in both engines simultaneously.
func TestQueryNameParity(t *testing.T) {
	t.Parallel()

	pgNames := collectQueryNames(t, "queries/pg")
	sqliteNames := collectQueryNames(t, "queries/sqlite")

	assert.Equal(t, pgNames, sqliteNames,
		"query name sets must be identical between pg and sqlite.\npg-only: %v\nsqlite-only: %v",
		diff(pgNames, sqliteNames), diff(sqliteNames, pgNames))
}

func diff(a, b []string) []string {
	bset := make(map[string]bool, len(b))
	for _, v := range b {
		bset[v] = true
	}
	var out []string
	for _, v := range a {
		if !bset[v] {
			out = append(out, v)
		}
	}
	return out
}
