package store

import (
	"encoding/json"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
)

const TimestampFormat = "2006-01-02T15:04:05.000000Z"

func FormatTimestamp(t time.Time) string {
	return t.UTC().Format(TimestampFormat)
}

func UUIDsToJSON(ids []uuid.UUID) string {
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = id.String()
	}
	b, _ := json.Marshal(strs)
	return string(b)
}

// Type aliases so service code continues to use store.JSONStringSlice / store.Base64Bytes / store.BoolInt.
type JSONStringSlice = stypes.JSONStringSlice
type Base64Bytes = stypes.Base64Bytes
type BoolInt = stypes.BoolInt
type NullBoolInt = stypes.NullBoolInt
