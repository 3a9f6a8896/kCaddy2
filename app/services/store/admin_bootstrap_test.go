package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openTestDB(t *testing.T) *store.DB {
	t.Helper()
	ctx := t.Context()

	dsn := "sqlite://" + t.TempDir() + "/admin_bootstrap.db"
	require.NoError(t, store.Migrate(ctx, dsn))

	db, err := store.Open(ctx, dsn, 0)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	return db
}

// TestEnsureAdminUserSolo_SingleAdminNoDevAccounts asserts solo mode:
// EnsureAdminUserWithOptions run without SeedDevAccounts leaves exactly one
// user, forces RequirePasswordChange on the generated password, and writes
// the password to a 0600 bootstrap file instead of stdout.
func TestEnsureAdminUserSolo_SingleAdminNoDevAccounts(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t)

	bootstrapPath := filepath.Join(t.TempDir(), "bootstrap", "admin-password.txt")
	var stdout strings.Builder

	require.NoError(t, store.EnsureAdminUserWithOptions(ctx, db, &stdout, store.AdminBootstrapOptions{
		RequirePasswordChange: true,
		BootstrapFilePath:     bootstrapPath,
	}))

	users, err := db.Q().ListUsers(ctx)
	require.NoError(t, err)
	require.Len(t, users, 1, "solo mode must not seed dev accounts — exactly the admin user")
	assert.Equal(t, "admin", users[0].Alias)

	// Password must not have been printed to stdout — it went to the file.
	assert.NotContains(t, stdout.String(), "Password:")

	info, err := os.Stat(bootstrapPath)
	require.NoError(t, err, "bootstrap file must exist")
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	contents, err := os.ReadFile(bootstrapPath)
	require.NoError(t, err)
	assert.Contains(t, string(contents), "password:")

	fetched, err := db.Q().GetUserByAlias(ctx, "admin")
	require.NoError(t, err)
	assert.True(t, bool(fetched.RequirePasswordChange), "generated solo password must require a change on first login")
}

// TestEnsureAdminUser_TeamModeUnchanged pins the pre-existing team-mode
// behavior: RequirePasswordChange stays false and the password is printed to
// w, not written to a file.
func TestEnsureAdminUser_TeamModeUnchanged(t *testing.T) {
	ctx := t.Context()
	db := openTestDB(t)

	var stdout strings.Builder
	require.NoError(t, store.EnsureAdminUser(ctx, db, &stdout))

	assert.Contains(t, stdout.String(), "Password:")

	fetched, err := db.Q().GetUserByAlias(ctx, "admin")
	require.NoError(t, err)
	assert.False(t, bool(fetched.RequirePasswordChange))
}

func TestRequirePostgresDSN(t *testing.T) {
	tests := []struct {
		name    string
		dsn     string
		wantErr bool
	}{
		{"postgres scheme ok", "postgres://user:pass@localhost/db", false},
		{"postgresql scheme ok", "postgresql://user:pass@localhost/db", false},
		{"sqlite rejected", "sqlite://file.db", true},
		{"file rejected", "file:test.db", true},
		{"memory rejected", ":memory:", true},
		{"empty rejected", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := store.RequirePostgresDSN(tc.dsn)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestRequirePostgresDSN_RedactsCredentials(t *testing.T) {
	err := store.RequirePostgresDSN("sqlite://user:supersecret@localhost/db")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "supersecret")
}
