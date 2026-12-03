package scenariostore_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
)

// TestEveryStarterMetaHasYAMLAndVariables asserts that for every id in
// starterMeta there is both an embedded <id>.yaml and an embedded
// <id>.variables.json (or the missing-variables-file path returns the empty
// schema bytes).
func TestEveryStarterMetaHasYAMLAndVariables(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range scenariostore.StarterMeta() {
		if seen[m.ID] {
			t.Errorf("duplicate id in StarterMeta: %q", m.ID)
		}
		seen[m.ID] = true
		content, err := scenariostore.StarterContent(m.ID)
		if err != nil || len(content) == 0 {
			t.Errorf("starter %q: missing or empty yaml (%v)", m.ID, err)
		}
		vars, err := scenariostore.Variables(m.ID)
		if err != nil {
			t.Errorf("starter %q: Variables error: %v", m.ID, err)
			continue
		}
		if _, err := scenariostore.DecodeSchema(vars); err != nil {
			t.Errorf("starter %q: schema decode error: %v (raw=%s)", m.ID, err, string(vars))
		}
	}
}
