package logs

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/google/uuid"
)

const (
	defaultPageLimit = 50
	maxPageLimit     = 200
)

type cursorToken struct {
	OccurredAt time.Time
	ID         uuid.UUID
}

func normalizeLimit(limit *api.Limit) int32 {
	if limit == nil || *limit <= 0 {
		return defaultPageLimit
	}
	if *limit > maxPageLimit {
		return maxPageLimit
	}
	return int32(*limit)
}

func encodeCursor(occurredAt time.Time, id uuid.UUID) string {
	raw := occurredAt.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(cursor *string) (cursorToken, bool) {
	if cursor == nil || strings.TrimSpace(*cursor) == "" {
		return cursorToken{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(*cursor))
	if err != nil {
		return cursorToken{}, false
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return cursorToken{}, false
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return cursorToken{}, false
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return cursorToken{}, false
	}
	return cursorToken{OccurredAt: ts, ID: id}, true
}

func pageLimitPlusOne(limit int32) int32 {
	return limit + 1
}

func nextCursorFromPage[T any](
	items []T,
	limit int32,
	occurredAt func(T) time.Time,
	id func(T) uuid.UUID,
) (*string, []T) {
	if int32(len(items)) <= limit {
		return nil, items
	}
	page := items[:limit]
	last := page[len(page)-1]
	next := encodeCursor(occurredAt(last), id(last))
	return &next, page
}

func filterString(filter *api.Filter) *string {
	if filter == nil {
		return nil
	}
	trimmed := strings.TrimSpace(string(*filter))
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func cursorSQLArgs(cursor *api.Cursor) (*time.Time, *uuid.UUID, bool) {
	if cursor == nil {
		return nil, nil, false
	}
	c := string(*cursor)
	tok, ok := decodeCursor(&c)
	if !ok {
		return nil, nil, false
	}
	ts := tok.OccurredAt
	id := tok.ID
	return &ts, &id, true
}

func cursorDecodeError(cursor *api.Cursor) error {
	if cursor == nil || strings.TrimSpace(string(*cursor)) == "" {
		return nil
	}
	c := string(*cursor)
	if _, ok := decodeCursor(&c); !ok {
		return fmt.Errorf("invalid cursor")
	}
	return nil
}

func filterNullString(filter *api.Filter) sql.NullString {
	s := filterString((*string)(filter))
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func derefUUID(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.UUID{}
	}
	return *id
}
