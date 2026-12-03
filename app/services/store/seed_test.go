package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/stretchr/testify/require"
)

// TestSeedDevAccountsOnLocalDB migrates and seeds when DATABASE_URL is set.
// Use: DATABASE_URL=postgres://... go test -run TestSeedDevAccountsOnLocalDB ./app/services/store/
func TestSeedDevAccountsOnLocalDB(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}

	ctx := context.Background()
	require.NoError(t, store.Migrate(ctx, url))

	db, err := store.Open(ctx, url, 5)
	require.NoError(t, err)
	defer db.Close()

	require.NoError(t, store.SeedDevAccounts(ctx, db))
}
