package scenariostore

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
)

// starters holds the built-in kcaddy.yaml templates served by the Guided tab.
// Each file validates with zero errors under caddyconfig.Lint with DocChecksError
// and an empty JailBase, and none carries a paths key (starters/NOTES.md).
//
//go:embed starters/*.yaml starters/*.variables.json
var starters embed.FS

// Starter is one built-in starter: its stable id, display name, description and
// the kcaddy.yaml document text.
type Starter struct{ ID, Name, Description, Content string }

// starterMeta is the id, display name and description of each starter, in display
// order. c2-generic leads the list by alpha order; the three evilginx starters,
// example and minimal follow. Content is read from the embedded starters/<id>.yaml
// at call time.
var starterMeta = []struct{ ID, Name, Description string }{
	{
		ID:   "c2-generic",
		Name: "C2 Generic",
		Description: "HTTP(S) listener with C2 path reverse-proxy, static www, bundled scanner/vendor blocks, " +
			"Coraza, nginx-style headers + 404.",
	},
	{
		ID:          "minimal",
		Name:        "Minimal",
		Description: "The smallest kcaddy.yaml that validates — a clean starting point to build on.",
	},
	{
		ID:          "example",
		Name:        "Example",
		Description: "A single site that forwards the CDN-supplied JA4 fingerprint header (from config/kcaddy.yaml.example).",
	},
	{
		ID:   "evilginx-google",
		Name: "Evilginx · Google Workspace",
		Description: "Relay in front of an Evilginx phishlet impersonating Google Workspace SSO — " +
			"gws-mimicking response headers, scanner/bot filtering and lure-path matchers for the OAuth2 and signin flows.",
	},
	{
		ID:   "evilginx-o365",
		Name: "Evilginx · Microsoft 365",
		Description: "Relay in front of an Evilginx phishlet impersonating Microsoft 365 / Azure AD login — " +
			"IIS-mimicking response headers, scanner filtering and lure-path matchers for the common OAuth2 flow.",
	},
	{
		ID:   "evilginx-okta",
		Name: "Evilginx · Okta",
		Description: "Relay in front of an Evilginx phishlet impersonating an Okta org login — " +
			"scanner filtering and lure-path matchers for the SAML SSO and classic login/authn flows.",
	},
}

// Starters returns the built-in starter templates in display order. It panics
// only if an embedded file is missing, which the //go:embed directive prevents at
// build time.
func Starters() []Starter {
	out := make([]Starter, 0, len(starterMeta))
	for _, m := range starterMeta {
		data, err := starters.ReadFile("starters/" + m.ID + ".yaml")
		if err != nil {
			panic(fmt.Sprintf("scenariostore: embedded starter %q missing: %v", m.ID, err))
		}
		out = append(out, Starter{ID: m.ID, Name: m.Name, Description: m.Description, Content: string(data)})
	}
	return out
}

// Meta is the id/name/description tuple for one starter.
type Meta struct{ ID, Name, Description string }

// StarterMeta lists the registered starters in display order without reading
// the embedded YAML content (used by manifest emitters and lint tests).
func StarterMeta() []Meta {
	out := make([]Meta, 0, len(starterMeta))
	for _, m := range starterMeta {
		out = append(out, Meta{ID: m.ID, Name: m.Name, Description: m.Description})
	}
	return out
}

// Variables returns the raw JSON bytes of the variables schema shipped with
// starter id. When no <id>.variables.json file is embedded the canonical empty
// schema {"version":"1","fields":[]} is returned instead. The returned slice
// must not be mutated.
func Variables(id string) ([]byte, error) {
	if !isKnownStarter(id) {
		return nil, fmt.Errorf("scenariostore: unknown starter %q", id)
	}
	data, err := starters.ReadFile("starters/" + id + ".variables.json")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			out := make([]byte, len(emptySchemaBytes))
			copy(out, emptySchemaBytes)
			return out, nil
		}
		return nil, err
	}
	return data, nil
}

// SchemaFor decodes Variables(id) into Schema; validation is performed by
// DecodeSchema.
func SchemaFor(id string) (Schema, error) {
	raw, err := Variables(id)
	if err != nil {
		return Schema{}, err
	}
	return DecodeSchema(raw)
}

// isKnownStarter reports whether id is in starterMeta.
func isKnownStarter(id string) bool {
	for _, m := range starterMeta {
		if m.ID == id {
			return true
		}
	}
	return false
}

// StarterContent returns the embedded kcaddy.yaml bytes for starter id, with
// the same error semantics as Variables.
func StarterContent(id string) ([]byte, error) {
	if !isKnownStarter(id) {
		return nil, fmt.Errorf("scenariostore: unknown starter %q", id)
	}
	return starters.ReadFile("starters/" + id + ".yaml")
}
