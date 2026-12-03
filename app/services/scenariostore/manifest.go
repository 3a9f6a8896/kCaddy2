package scenariostore

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// ManifestVersion is the manifest schema version. Bump only on wire shape change.
const ManifestVersion = "1"

// ManifestEntry is one starter row of the release manifest.
type ManifestEntry struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	VariablesRef string `json:"variables_ref"`
}

// Manifest is the wire shape of starters/manifest.json.
type Manifest struct {
	ManifestVersion string          `json:"manifest_version"`
	GeneratedAt     string          `json:"generated_at"`
	Starters        []ManifestEntry `json:"starters"`
}

// BuildManifest assembles the manifest from StarterMeta plus a static
// generated-at stamp. Callers hand this to json.Marshal (or use ManifestJSON).
func BuildManifest(generatedAt string) Manifest {
	entries := make([]ManifestEntry, 0, len(starterMeta))
	for _, m := range starterMeta {
		entries = append(entries, ManifestEntry{
			ID:           m.ID,
			Name:         m.Name,
			Description:  m.Description,
			VariablesRef: m.ID + ".variables.json",
		})
	}
	return Manifest{
		ManifestVersion: ManifestVersion,
		GeneratedAt:     generatedAt,
		Starters:        entries,
	}
}

// ManifestJSON is the canonical pretty-printed JSON encoding of BuildManifest,
// shared between the release artifact and the CLI's `starter list --json`
// output so both carry byte-identical bytes.
func ManifestJSON(generatedAt string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(BuildManifest(generatedAt)); err != nil {
		return nil, fmt.Errorf("scenariostore: marshal manifest: %w", err)
	}
	return buf.Bytes(), nil
}
