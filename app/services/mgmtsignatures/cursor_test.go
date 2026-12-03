package mgmtsignatures

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeysetCursor_RoundTripAndRejectsOffset(t *testing.T) {
	t.Parallel()
	id := uuid.Must(uuid.NewV7())
	ts := time.Date(2026, 9, 14, 12, 0, 0, 123456789, time.UTC)
	enc := encodeKeysetCursor(ts, id)
	assert.True(t, len(enc) > 5 && enc[:5] == cursorPrefix)

	got, err := decodeKeysetCursor(enc)
	require.NoError(t, err)
	assert.Equal(t, id, got.ID)
	assert.True(t, ts.Equal(got.LastSeenAt))

	_, err = decodeKeysetCursor("cur1.MQ")
	require.ErrorIs(t, err, ErrInvalidCursor)

	_, err = decodeKeysetCursor("not-a-cursor")
	require.ErrorIs(t, err, ErrInvalidCursor)

	_, err = decodeKeysetCursor("sig1.???")
	require.ErrorIs(t, err, ErrInvalidCursor)
}
