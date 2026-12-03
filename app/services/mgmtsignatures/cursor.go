package mgmtsignatures

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const cursorPrefix = "sig1."

type keysetCursor struct {
	LastSeenAt time.Time
	ID         uuid.UUID
}

func encodeKeysetCursor(lastSeenAt time.Time, id uuid.UUID) string {
	payload := lastSeenAt.UTC().Format(time.RFC3339Nano) + "\x00" + id.String()
	return cursorPrefix + base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func decodeKeysetCursor(cursor string) (keysetCursor, error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return keysetCursor{}, ErrInvalidCursor
	}
	if !strings.HasPrefix(cursor, cursorPrefix) {
		return keysetCursor{}, ErrInvalidCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, cursorPrefix))
	if err != nil {
		return keysetCursor{}, fmt.Errorf("%w: encoding", ErrInvalidCursor)
	}
	parts := strings.SplitN(string(raw), "\x00", 2)
	if len(parts) != 2 {
		return keysetCursor{}, ErrInvalidCursor
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return keysetCursor{}, fmt.Errorf("%w: timestamp", ErrInvalidCursor)
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return keysetCursor{}, fmt.Errorf("%w: id", ErrInvalidCursor)
	}
	return keysetCursor{LastSeenAt: ts.UTC(), ID: id}, nil
}
