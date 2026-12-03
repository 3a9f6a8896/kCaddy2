package engagement

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/google/uuid"
)

func mapString(m map[string]interface{}, key string) (string, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return "", false
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t), t != ""
	case json.Number:
		return t.String(), true
	default:
		return fmt.Sprint(t), true
	}
}

func mapUUID(m map[string]interface{}, key string) (uuid.UUID, error) {
	raw, ok := mapString(m, key)
	if !ok || raw == "" {
		return uuid.Nil, fmt.Errorf("missing %s", key)
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid %s: %w", key, err)
	}
	return id, nil
}

func mapBool(m map[string]interface{}, key string, defaultVal bool) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return defaultVal
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		b, err := strconv.ParseBool(t)
		if err != nil {
			return defaultVal
		}
		return b
	default:
		return defaultVal
	}
}

func confirmFromData(data *api.BackupPayload_Data) bool {
	if data == nil {
		return false
	}
	if _, ok := data.AdditionalProperties["confirm_overwrite"]; ok {
		return true
	}
	return false
}
