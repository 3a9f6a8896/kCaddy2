package agents_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/3a9f6a8896/kcaddy2/app/services/agents"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openAgentsTestDB(t *testing.T) *store.DB {
	t.Helper()
	ctx := t.Context()
	dsn := "sqlite://" + t.TempDir() + "/agents.db"
	require.NoError(t, store.Migrate(ctx, dsn))
	db, err := store.Open(ctx, dsn, 0)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	return db
}

func TestEnrollBootstrapAgent_StoresHashOnly(t *testing.T) {
	ctx := t.Context()
	db := openAgentsTestDB(t)
	const pepper = "test-pepper"
	const raw = "bootstrap-token-abc"

	id, err := agents.EnrollBootstrapAgent(ctx, db, pepper, "agent-one", raw)
	require.NoError(t, err)
	require.NotEmpty(t, id)

	creds, err := agents.ListCredentials(ctx, db)
	require.NoError(t, err)
	require.Len(t, creds, 1)
	assert.Equal(t, id, creds[0].ID)
	assert.Equal(t, agentproto.HashToken(raw, pepper), creds[0].TokenHash)

	id2, err := agents.EnrollBootstrapAgent(ctx, db, pepper, "agent-one", raw)
	require.NoError(t, err)
	assert.Equal(t, id, id2, "bootstrap enroll must be idempotent on token hash")
}
