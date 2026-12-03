package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
)

// catalogSection is the wire shape of one caddyconfig.Section. It is serialised
// in place of api.MgmtConfigSection because the generated MgmtConfigField models
// nested fields/variants as free-form objects (a self-$ref crashes the zod
// generator, apps/console/scripts/generate-zod.mjs); this type carries them
// recursively, in snake_case, and omits zero values except the always-present
// keys.
type catalogSection struct {
	ID          string         `json:"id"`
	YAMLPath    string         `json:"yaml_path"`
	Kind        string         `json:"kind"`
	KeyField    string         `json:"key_field,omitempty"`
	NamePattern string         `json:"name_pattern,omitempty"`
	Templatable bool           `json:"templatable"`
	Group       string         `json:"group"`
	Label       string         `json:"label"`
	Fields      []catalogField `json:"fields"`
}

// catalogField is the wire shape of one caddyconfig.Field, recursive for the
// nested fields of objects and the variants of a one_of.
type catalogField struct {
	Key             string         `json:"key"`
	Type            string         `json:"type"`
	Required        bool           `json:"required"`
	Default         any            `json:"default,omitempty"`
	Pattern         string         `json:"pattern,omitempty"`
	AdvisoryPattern string         `json:"advisory_pattern,omitempty"`
	Enum            []string       `json:"enum,omitempty"`
	Min             *int           `json:"min,omitempty"`
	Max             *int           `json:"max,omitempty"`
	MaxLen          int            `json:"max_len,omitempty"`
	RefTarget       string         `json:"ref_target,omitempty"`
	ExclusiveGroup  string         `json:"exclusive_group,omitempty"`
	Fields          []catalogField `json:"fields,omitempty"`
	Variants        []catalogField `json:"variants,omitempty"`
}

func toCatalogFields(fields []caddyconfig.Field) []catalogField {
	if len(fields) == 0 {
		return nil
	}
	out := make([]catalogField, 0, len(fields))
	for _, f := range fields {
		out = append(out, catalogField{
			Key:             f.Key,
			Type:            string(f.Type),
			Required:        f.Required,
			Default:         f.Default,
			Pattern:         f.Pattern,
			AdvisoryPattern: f.AdvisoryPattern,
			Enum:            f.Enum,
			Min:             f.Min,
			Max:             f.Max,
			MaxLen:          f.MaxLen,
			RefTarget:       f.RefTarget,
			ExclusiveGroup:  f.ExclusiveGroup,
			Fields:          toCatalogFields(f.Fields),
			Variants:        toCatalogFields(f.Variants),
		})
	}
	return out
}

// catalogSections serialises caddyconfig.Catalog() to the wire shape.
func catalogSections() []catalogSection {
	secs := caddyconfig.Catalog()
	out := make([]catalogSection, 0, len(secs))
	for _, s := range secs {
		out = append(out, catalogSection{
			ID:          s.ID,
			YAMLPath:    s.YAMLPath,
			Kind:        string(s.Kind),
			KeyField:    s.KeyField,
			NamePattern: s.NamePattern,
			Templatable: s.Templatable,
			Group:       s.Group,
			Label:       s.Label,
			Fields:      toCatalogFields(s.Fields),
		})
	}
	return out
}

// handleGetConfigCatalog serialises the field catalogue the forms render from.
// version is the hex sha256 of the serialised sections JSON — stable across calls
// in one binary; clients cache by it. No ETag, no conditional requests.
func (e mgmtRouteEnv) handleGetConfigCatalog(w http.ResponseWriter, _ *http.Request) {
	sections := catalogSections()
	raw, err := json.Marshal(sections)
	if err != nil {
		writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	sum := sha256.Sum256(raw)
	writeJSON(w, http.StatusOK, struct {
		Version  string           `json:"version"`
		Sections []catalogSection `json:"sections"`
	}{Version: hex.EncodeToString(sum[:]), Sections: sections})
}

// handleListConfigStarters returns the built-in starter documents for the Guided
// tab. The list is static, so next_cursor is always null.
func (e mgmtRouteEnv) handleListConfigStarters(w http.ResponseWriter, _ *http.Request) {
	list := scenariostore.Starters()
	data := make([]api.MgmtConfigStarter, 0, len(list))
	for _, s := range list {
		data = append(data, api.MgmtConfigStarter{
			Id: s.ID, Name: s.Name, Description: s.Description, Content: s.Content,
		})
	}
	writeJSON(w, http.StatusOK, api.MgmtConfigStarterList{Data: data, NextCursor: nil})
}
