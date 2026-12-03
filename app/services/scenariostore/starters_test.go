package scenariostore_test

import (
	"regexp"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

var starterIDRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// TestStartersLintClean asserts every built-in starter validates with zero errors
// under the create-path lint rules, carries no paths key (so it is creatable in
// any engagement jail), and has a valid id.
func TestStartersLintClean(t *testing.T) {
	list := scenariostore.Starters()
	require.NotEmpty(t, list)

	seen := map[string]bool{}
	for _, s := range list {
		t.Run(s.ID, func(t *testing.T) {
			assert.True(t, starterIDRE.MatchString(s.ID), "id %q must match %s", s.ID, starterIDRE.String())
			assert.False(t, seen[s.ID], "duplicate starter id %q", s.ID)
			seen[s.ID] = true
			assert.NotEmpty(t, s.Name)
			assert.NotEmpty(t, s.Content)

			// Template-shaped starters (non-empty variables schema) are not
			// stand-alone YAML; their lint runs through Render in the render
			// tests. Only plain starters are linted from raw bytes here.
			schema, err := scenariostore.SchemaFor(s.ID)
			require.NoError(t, err, "starter %q schema decode", s.ID)
			if len(schema.Fields) > 0 {
				return
			}

			var top map[string]any
			require.NoError(t, yaml.Unmarshal([]byte(s.Content), &top), "starter %q must be a YAML mapping", s.ID)
			_, hasPaths := top["paths"]
			assert.False(t, hasPaths, "starter %q must not contain a paths key", s.ID)

			res := caddyconfig.Lint([]byte(s.Content), caddyconfig.LintOptions{DocChecks: caddyconfig.DocChecksError})
			var errs []caddyconfig.Issue
			for _, iss := range res.Issues {
				if iss.Severity == caddyconfig.SeverityError {
					errs = append(errs, iss)
				}
			}
			assert.Empty(t, errs, "starter %q must lint with zero errors, got %#v", s.ID, errs)
		})
	}
}

// TestStartersHaveMinimalAndExample asserts the two required starters are present.
func TestStartersHaveMinimalAndExample(t *testing.T) {
	have := map[string]bool{}
	for _, s := range scenariostore.Starters() {
		have[s.ID] = true
	}
	assert.True(t, have["minimal"], "minimal starter is required")
	assert.True(t, have["example"], "example starter is required")
}
