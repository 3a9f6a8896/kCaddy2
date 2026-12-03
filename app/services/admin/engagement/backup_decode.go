package engagement

import (
	"encoding/json"
	"fmt"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
)

// ParseImportPayload decodes backup import JSON and normalizes data.confirm_overwrite boolean.
func ParseImportPayload(raw []byte) (api.BackupPayload, error) {
	var envelope struct {
		Version         string                 `json:"version"`
		Scope           api.BackupPayloadScope `json:"scope"`
		ExportedAt      *string                `json:"exported_at,omitempty"`
		SecretsIncluded *bool                  `json:"secrets_included,omitempty"`
		Data            json.RawMessage        `json:"data,omitempty"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return api.BackupPayload{}, err
	}
	payload := api.BackupPayload{
		Version:         envelope.Version,
		Scope:           envelope.Scope,
		SecretsIncluded: envelope.SecretsIncluded,
	}
	if len(envelope.Data) == 0 {
		return payload, nil
	}
	var dataFields map[string]json.RawMessage
	if err := json.Unmarshal(envelope.Data, &dataFields); err != nil {
		return api.BackupPayload{}, err
	}
	var confirm bool
	if cRaw, ok := dataFields["confirm_overwrite"]; ok {
		_ = json.Unmarshal(cRaw, &confirm)
		delete(dataFields, "confirm_overwrite")
	}
	fixed, err := json.Marshal(dataFields)
	if err != nil {
		return api.BackupPayload{}, err
	}
	var data api.BackupPayload_Data
	if err := json.Unmarshal(fixed, &data); err != nil {
		return api.BackupPayload{}, fmt.Errorf("data: %w", err)
	}
	if confirm {
		if data.AdditionalProperties == nil {
			data.AdditionalProperties = map[string][]map[string]interface{}{}
		}
		data.AdditionalProperties["confirm_overwrite"] = []map[string]interface{}{{"accepted": true}}
	}
	payload.Data = &data
	return payload, nil
}
