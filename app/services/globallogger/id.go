package globallogger

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// rowIDNamespace is a fixed UUID namespace for deterministic row ids (OpenAPI format:uuid).
var rowIDNamespace = uuid.MustParse("7c4d8e2a-1b3f-5a69-8c0d-e1f2a3b4c5d6")

const cursorPrefix = "cur1."

// EncodeID builds a stable UUID row id from JSONL basename + byte offset (SHA-1 name UUID).
func EncodeID(file string, offset int64) string {
	payload := file + "\x00" + strconv.FormatInt(offset, 10)
	return uuid.NewSHA1(rowIDNamespace, []byte(payload)).String()
}

// DecodeID is retained for tests/callers that still pass legacy gl1.* ids.
// UUID row ids are not reversible — Get looks up by id string directly.
func DecodeID(id string) (file string, offset int64, err error) {
	const idPrefix = "gl1."
	if !strings.HasPrefix(id, idPrefix) {
		return "", 0, fmt.Errorf("globallogger: invalid id prefix")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(id, idPrefix))
	if err != nil {
		return "", 0, fmt.Errorf("globallogger: invalid id encoding: %w", err)
	}
	parts := strings.SplitN(string(raw), "\x00", 2)
	if len(parts) != 2 {
		return "", 0, fmt.Errorf("globallogger: invalid id payload")
	}
	off, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("globallogger: invalid id offset: %w", err)
	}
	return parts[0], off, nil
}

func encodeCursor(offset int64) string {
	return cursorPrefix + base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(offset, 10)))
}

func decodeCursor(cursor string) (int64, error) {
	if !strings.HasPrefix(cursor, cursorPrefix) {
		// Legacy: EncodeID("cursor", offset) was reused; reject non-cur1 cursors cleanly.
		if file, off, err := DecodeID(cursor); err == nil && file == "cursor" {
			return off, nil
		}
		return 0, fmt.Errorf("globallogger: invalid cursor")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, cursorPrefix))
	if err != nil {
		return 0, fmt.Errorf("globallogger: invalid cursor encoding: %w", err)
	}
	off, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("globallogger: invalid cursor offset: %w", err)
	}
	return off, nil
}
