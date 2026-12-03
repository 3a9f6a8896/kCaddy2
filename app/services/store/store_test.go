package store_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPasswordHelpers exercises argon2id hash/verify round-trip.
func TestPasswordHelpers(t *testing.T) {
	t.Parallel()

	hash, err := store.HashPassword("hunter2")
	require.NoError(t, err)
	assert.NotEmpty(t, hash)
	assert.Contains(t, hash, "$argon2id$")

	assert.NoError(t, store.VerifyPassword("hunter2", hash))
	assert.ErrorIs(t, store.VerifyPassword("wrong", hash), store.ErrPasswordMismatch)
}
