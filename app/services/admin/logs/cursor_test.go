package logs

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestEncodeDecodeCursor(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	enc := encodeCursor(at, id)
	tok, ok := decodeCursor(&enc)
	require.True(t, ok)
	require.True(t, at.Equal(tok.OccurredAt))
	require.Equal(t, id, tok.ID)
}

func TestNextCursorFromPage(t *testing.T) {
	type row struct {
		at time.Time
		id uuid.UUID
	}
	at1 := time.Now().UTC()
	at2 := at1.Add(-time.Minute)
	rows := []row{
		{at: at1, id: uuid.New()},
		{at: at2, id: uuid.New()},
		{at: at2.Add(-time.Minute), id: uuid.New()},
	}
	next, page := nextCursorFromPage(rows, 2, func(r row) time.Time { return r.at }, func(r row) uuid.UUID { return r.id })
	require.NotNil(t, next)
	require.Len(t, page, 2)
}

func TestCursorDecodeError(t *testing.T) {
	bad := "not-a-cursor"
	require.Error(t, cursorDecodeError(&bad))
}
