package mgmtfiles_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"github.com/stretchr/testify/assert"
)

// TestPathGuard_EngagementStore pins the narrow scenario-store guard: it protects
// state.json and the scenarios/, templates/ and .trash/ trees of one engagement
// from File Explorer delete/rename/move/duplicate/create/upload/write, and it
// never over-reaches onto engagements.json, an engagement's kcaddy.yaml, its
// kcaddyd.log, or its www/, logs/ and assets/ trees.
func TestPathGuard_EngagementStore(t *testing.T) {
	t.Parallel()
	g := mgmtfiles.NewPathGuard("config/kcaddy.yaml")

	guarded := []string{
		"engagements/ab12cd34/state.json",
		"engagements/ab12cd34/scenarios",
		"engagements/ab12cd34/scenarios/base.yaml",
		"engagements/ab12cd34/templates",
		"engagements/ab12cd34/templates/headers/x.yaml",
		"engagements/ab12cd34/.trash",
		"engagements/ab12cd34/.trash/20200101T000000Z-scenario-base-aabbccdd.yaml",
		"engagements/default-1a2b3c4d/scenarios/base.yaml",
	}
	for _, p := range guarded {
		assert.True(t, g.IsProtected(contract.Config, p), "delete/rename/move must be refused: %q", p)
		assert.True(t, g.IsWriteForbidden(contract.Config, p), "write/create/upload must be refused: %q", p)
	}

	notGuarded := []string{
		"engagements.json",
		"engagements/ab12cd34/kcaddy.yaml",
		"engagements/ab12cd34/kcaddyd.log",
		"engagements/ab12cd34/www/index.html",
		"engagements/ab12cd34/logs/access.log",
		"engagements/ab12cd34/assets/logo.png",
	}
	for _, p := range notGuarded {
		assert.False(t, g.IsProtected(contract.Config, p), "the store guard must NOT match %q", p)
		assert.False(t, g.IsWriteForbidden(contract.Config, p), "the store guard must NOT match %q", p)
	}
}

// TestPathGuard_EngagementStoreDoesNotMatchJSONOrKcaddy is the explicit over-guard
// regression: engagements.json and engagements/<id>/kcaddy.yaml keep their
// prior behaviour (neither protected nor write-forbidden by the store helper).
func TestPathGuard_EngagementStoreDoesNotMatchJSONOrKcaddy(t *testing.T) {
	t.Parallel()
	g := mgmtfiles.NewPathGuard("config/kcaddy.yaml")

	assert.False(t, g.IsProtected(contract.Config, "engagements.json"))
	assert.False(t, g.IsWriteForbidden(contract.Config, "engagements.json"))
	assert.False(t, g.IsProtected(contract.Config, "engagements/ab12cd34/kcaddy.yaml"))
	assert.False(t, g.IsWriteForbidden(contract.Config, "engagements/ab12cd34/kcaddy.yaml"))
}
