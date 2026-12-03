package scenariostore_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtscenario"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestComponentID_MatchesLegacy pins that the new derivation equals the legacy
// mgmtscenario one, so a component keeps one stable id across both APIs.
func TestComponentID_MatchesLegacy(t *testing.T) {
	cases := [][2]string{
		{"headers", "sec"},
		{"reverse_proxy", "api"},
		{"sites", "shop"},
		{"paths", "default"},
		{"caddyfile", "default"},
	}
	for _, c := range cases {
		assert.Equal(t, mgmtscenario.ComponentID(c[0], c[1]), scenariostore.ComponentID(c[0], c[1]),
			"section %q name %q", c[0], c[1])
	}
}

// TestListComponents_VirtualNoStoreDir lists the objects of kcaddy.yaml through a
// virtual scenario and proves no store directory is created.
func TestListComponents_VirtualNoStoreDir(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, headersContent(p.JailBase, "profa", "profb"))

	page, err := scenariostore.New().ListComponents(context.Background(), p, "default", "", "", 0)
	require.NoError(t, err)

	byName := map[string]scenariostore.ComponentRow{}
	for _, row := range page.Data {
		byName[row.Section+"/"+row.Name] = row
	}
	assert.Contains(t, byName, "paths/default")
	assert.Contains(t, byName, "headers/profa")
	assert.Contains(t, byName, "headers/profb")
	assert.Equal(t, scenariostore.ComponentID("headers", "profa"), byName["headers/profa"].ID)

	_, statErr := os.Stat(p.Dir)
	assert.True(t, os.IsNotExist(statErr), "a component list must not create the store dir")
}

func TestListComponents_BadSectionAndSectionFilter(t *testing.T) {
	p := newPaths(t)
	writeKcaddy(t, p, headersContent(p.JailBase, "profa"))
	st := scenariostore.New()

	_, err := st.ListComponents(context.Background(), p, "default", "nope", "", 0)
	assert.ErrorIs(t, err, scenariostore.ErrInvalidSection)

	page, err := st.ListComponents(context.Background(), p, "default", "headers", "", 0)
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	assert.Equal(t, "profa", page.Data[0].Name)
}

func TestGetComponent_UnknownAndAmbiguous(t *testing.T) {
	p := newPaths(t)
	dup := fmt.Sprintf("paths:\n  root: %q\nsites:\n  - sitename: dup\n    domains: a.example\n  - sitename: dup\n    domains: b.example\n", p.JailBase)
	writeKcaddy(t, p, dup)
	st := scenariostore.New()

	_, err := st.GetComponent(context.Background(), p, "default", "headers", scenariostore.ComponentID("headers", "nope"))
	assert.ErrorIs(t, err, scenariostore.ErrNotFound)

	_, err = st.GetComponent(context.Background(), p, "default", "sites", scenariostore.ComponentID("sites", "dup"))
	assert.ErrorIs(t, err, scenariostore.ErrAmbiguous)
}
