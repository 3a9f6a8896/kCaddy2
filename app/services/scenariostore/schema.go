package scenariostore

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Schema is the variables schema shipped alongside a starter: the set of inputs
// a caller must bind before the starter YAML template renders.
type Schema struct {
	Version string        `json:"version"`
	Fields  []SchemaField `json:"fields"`
}

// SchemaField describes one variable binding. Not every key is meaningful for
// every Type; strictDecoder rejects unknown keys and validate() rejects keys
// outside the type's set.
type SchemaField struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Label    string   `json:"label"`
	Values   []string `json:"values,omitempty"`
	Default  any      `json:"default,omitempty"`
	MinItems int      `json:"minItems,omitempty"`
	Required bool     `json:"required,omitempty"`
}

// validSchemaTypes is the closed set of field types the render engine accepts.
var validSchemaTypes = map[string]bool{
	"enum":        true,
	"string":      true,
	"port":        true,
	"domain-list": true,
	"path":        true,
	"url":         true,
}

// DecodeSchema parses raw JSON bytes into Schema with a strict decoder that
// rejects unknown keys and validates each field: type is in the closed set,
// enum.values is non-empty when type=enum, minItems only when type=domain-list.
func DecodeSchema(raw []byte) (Schema, error) {
	var s Schema
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Schema{}, fmt.Errorf("scenariostore: decode schema: %w", err)
	}
	if dec.More() {
		return Schema{}, fmt.Errorf("scenariostore: schema has trailing data")
	}
	if s.Version == "" {
		return Schema{}, fmt.Errorf("scenariostore: schema version is required")
	}
	ids := map[string]bool{}
	for i, f := range s.Fields {
		if f.ID == "" {
			return Schema{}, fmt.Errorf("scenariostore: field[%d].id is required", i)
		}
		if ids[f.ID] {
			return Schema{}, fmt.Errorf("scenariostore: field %q duplicated", f.ID)
		}
		ids[f.ID] = true
		if !validSchemaTypes[f.Type] {
			return Schema{}, fmt.Errorf("scenariostore: field %q unknown type %q", f.ID, f.Type)
		}
		if f.Type == "enum" && len(f.Values) == 0 {
			return Schema{}, fmt.Errorf("scenariostore: field %q enum requires non-empty values", f.ID)
		}
		if f.Type != "enum" && len(f.Values) != 0 {
			return Schema{}, fmt.Errorf("scenariostore: field %q values set but type %q is not enum", f.ID, f.Type)
		}
		if f.Type != "domain-list" && f.MinItems != 0 {
			return Schema{}, fmt.Errorf("scenariostore: field %q minItems only valid for domain-list", f.ID)
		}
	}
	return s, nil
}

// emptySchemaBytes is the canonical representation returned for starters with
// no variables schema file.
var emptySchemaBytes = []byte(`{"version":"1","fields":[]}`)
