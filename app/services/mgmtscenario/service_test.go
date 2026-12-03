package mgmtscenario_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtscenario"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubConfig struct {
	doc api.KcaddyConfigDocument
	err error
}

func (s stubConfig) ReadConfig(context.Context) (api.KcaddyConfigDocument, error) {
	return s.doc, s.err
}

func exists(v bool) *bool { return &v }

func shaHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func liveID() uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("kcaddy://mgmt/scenarios/live"))
}

func componentID(section, identity string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("kcaddy://mgmt/scenarios/live/"+section+"/"+identity))
}

func fixtureDoc(t *testing.T) (api.KcaddyConfigDocument, []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "kcaddy.yaml"))
	require.NoError(t, err)
	sha := shaHex(raw)
	mt := time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC)
	return api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
		Sha256:  &sha,
		Mtime:   &mt,
	}, raw
}

func TestConfigReaderSatisfiedByMgmtService(t *testing.T) {
	t.Parallel()
	var _ mgmtscenario.ConfigReader = (*mgmt.Service)(nil)
}

func TestList_MissingFileEmptyProjection(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false), Content: ""}})
	got, err := svc.List(t.Context())
	require.NoError(t, err)
	require.Len(t, got.Data, 1)
	assert.Nil(t, got.NextCursor)
	row := got.Data[0]
	assert.Equal(t, liveID(), uuid.UUID(row.Id))
	assert.Equal(t, "kcaddy.yaml", row.Name)
	assert.False(t, row.Builtin)
	assert.True(t, row.Live)
	assert.False(t, row.Exists)
	assert.True(t, row.DecodeOk)
	assert.EqualValues(t, 0, row.ObjectCount)
	assert.Nil(t, row.UpdatedAt)
	assert.Nil(t, row.Version)
}

func TestGet_MissingFileEmptyComponents(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false), Content: ""}})
	got, err := svc.Get(t.Context(), liveID())
	require.NoError(t, err)
	assert.False(t, got.Exists)
	assert.True(t, got.DecodeOk)
	assert.EqualValues(t, 0, got.ObjectCount)
	assert.Empty(t, got.Components.GlobalSettings)
	assert.Empty(t, got.Components.MainSite)
	assert.Empty(t, got.Components.ReverseProxy)
	assert.Empty(t, got.Components.ResponseHeaders)
	assert.Empty(t, got.Components.Filters)
	assert.Empty(t, got.Components.Matchers)
	assert.Empty(t, got.Components.Site)
	assert.NotNil(t, got.Components.GlobalSettings)
	assert.NotNil(t, got.Components.Site)
}

func TestGet_UndecodableFileEmptyComponents(t *testing.T) {
	t.Parallel()
	raw := []byte(": not yaml")
	sha := shaHex(raw)
	mt := time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
		Sha256:  &sha,
		Mtime:   &mt,
	}})
	got, err := svc.Get(t.Context(), liveID())
	require.NoError(t, err)
	assert.True(t, got.Exists)
	assert.False(t, got.DecodeOk)
	assert.EqualValues(t, 0, got.ObjectCount)
	assert.Empty(t, got.Components.GlobalSettings)
	assert.Empty(t, got.Components.Site)
	require.NotNil(t, got.Version)
	assert.Equal(t, sha, *got.Version)
	assert.Equal(t, &mt, got.UpdatedAt)
}

func TestGet_UnknownScenarioNotFound(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false)}})
	_, err := svc.Get(t.Context(), uuid.MustParse("11111111-1111-1111-1111-111111111111"))
	require.ErrorIs(t, err, mgmtscenario.ErrNotFound)
}

func TestFixtureProjection_Table(t *testing.T) {
	t.Parallel()
	doc, raw := fixtureDoc(t)
	svc := mgmtscenario.New(stubConfig{doc: doc})

	detail, err := svc.Get(t.Context(), liveID())
	require.NoError(t, err)
	assert.True(t, detail.Exists)
	assert.True(t, detail.DecodeOk)
	assert.Equal(t, "kcaddy.yaml", detail.Name)
	assert.False(t, detail.Builtin)
	assert.True(t, detail.Live)
	require.NotNil(t, detail.Version)
	assert.Equal(t, shaHex(raw), *detail.Version)
	assert.Equal(t, doc.Mtime, detail.UpdatedAt)

	type row struct {
		section  api.MgmtComponentSection
		name     string
		enabled  bool
		identity string
	}
	want := []row{
		{api.GlobalSettings, "default", true, "default"},
		{api.MainSite, "default", true, "default"},
		{api.ReverseProxy, "app", true, "app"},
		{api.ResponseHeaders, "alpha", true, "alpha"},
		{api.ResponseHeaders, "zebra", true, "zebra"},
		{api.Filters, "block_bots", true, "block_bots"},
		{api.Matchers, "hostex", true, "hostex"},
		{api.Site, "live", true, "0:live"},
		{api.Site, "parked", false, "1:parked"},
	}

	gotRows := flattenComponents(detail)
	require.Len(t, gotRows, len(want))
	assert.EqualValues(t, len(want), detail.ObjectCount)

	wantIDs := map[uuid.UUID]struct{}{}
	for i, exp := range want {
		got := gotRows[i]
		assert.Equal(t, exp.section, got.Section, "index %d section", i)
		assert.Equal(t, exp.name, got.Name, "index %d name", i)
		assert.Equal(t, exp.enabled, got.Enabled, "index %d enabled", i)
		id := componentID(string(exp.section), exp.identity)
		assert.Equal(t, id, uuid.UUID(got.Id), "index %d id identity=%s", i, exp.identity)
		wantIDs[id] = struct{}{}
		require.NotNil(t, got.Payload)
	}

	gotIDs := map[uuid.UUID]struct{}{}
	for _, c := range gotRows {
		gotIDs[uuid.UUID(c.Id)] = struct{}{}
	}
	assert.Equal(t, wantIDs, gotIDs)

	require.Len(t, detail.Components.ResponseHeaders, 2)
	assert.Equal(t, "alpha", detail.Components.ResponseHeaders[0].Name)
	assert.Equal(t, "zebra", detail.Components.ResponseHeaders[1].Name)
	require.Len(t, detail.Components.Site, 2)
	assert.Equal(t, "live", detail.Components.Site[0].Name)
	assert.Equal(t, "parked", detail.Components.Site[1].Name)

	require.Len(t, detail.Components.GlobalSettings, 1)
	gs := detail.Components.GlobalSettings[0].Payload
	require.Contains(t, gs, "paths")
	require.Contains(t, gs, "coraza")
	require.Contains(t, gs, "fingerprints")
	require.Contains(t, gs, "force_rebuild")
	coraza, ok := gs["coraza"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, coraza, "crs_enabled")
	assert.Equal(t, true, coraza["crs_enabled"])
	assert.NotContains(t, coraza, "enabled")

	require.Len(t, detail.Components.Site, 2)
	_, hasEnable := detail.Components.Site[1].Payload["enable"]
	assert.False(t, hasEnable, "site payload must use enabled, not enable")
	assert.Equal(t, false, detail.Components.Site[1].Payload["enabled"])
	assert.Equal(t, true, detail.Components.Site[0].Payload["enabled"])
}

func TestFixtureProjection_IdsStableAcrossCalls(t *testing.T) {
	t.Parallel()
	doc, _ := fixtureDoc(t)
	svc := mgmtscenario.New(stubConfig{doc: doc})
	a, err := svc.Get(t.Context(), liveID())
	require.NoError(t, err)
	b, err := svc.Get(t.Context(), liveID())
	require.NoError(t, err)
	assert.Equal(t, idsOf(flattenComponents(a)), idsOf(flattenComponents(b)))

	la, err := svc.ListComponents(t.Context(), liveID(), api.ResponseHeaders)
	require.NoError(t, err)
	lb, err := svc.ListComponents(t.Context(), liveID(), api.ResponseHeaders)
	require.NoError(t, err)
	assert.Equal(t, idsOf(la.Data), idsOf(lb.Data))
}

func TestListComponents_AndGetComponent(t *testing.T) {
	t.Parallel()
	doc, _ := fixtureDoc(t)
	svc := mgmtscenario.New(stubConfig{doc: doc})

	list, err := svc.ListComponents(t.Context(), liveID(), api.Site)
	require.NoError(t, err)
	assert.Nil(t, list.NextCursor)
	require.Len(t, list.Data, 2)
	assert.Equal(t, "live", list.Data[0].Name)
	assert.Equal(t, "parked", list.Data[1].Name)

	got, err := svc.GetComponent(t.Context(), liveID(), api.Site, list.Data[1].Id)
	require.NoError(t, err)
	assert.Equal(t, "parked", got.Name)
	assert.False(t, got.Enabled)

	_, err = svc.GetComponent(t.Context(), liveID(), api.Site, uuid.MustParse("11111111-1111-1111-1111-111111111111"))
	require.ErrorIs(t, err, mgmtscenario.ErrNotFound)

	_, err = svc.ListComponents(t.Context(), uuid.MustParse("11111111-1111-1111-1111-111111111111"), api.Site)
	require.ErrorIs(t, err, mgmtscenario.ErrNotFound)
}

func TestList_ReadConfigError(t *testing.T) {
	t.Parallel()
	svc := mgmtscenario.New(stubConfig{err: os.ErrPermission})
	_, err := svc.List(t.Context())
	require.Error(t, err)
}

func flattenComponents(d api.MgmtScenarioDetail) []api.MgmtComponent {
	out := make([]api.MgmtComponent, 0, d.ObjectCount)
	out = append(out, d.Components.GlobalSettings...)
	out = append(out, d.Components.MainSite...)
	out = append(out, d.Components.ReverseProxy...)
	out = append(out, d.Components.ResponseHeaders...)
	out = append(out, d.Components.Filters...)
	out = append(out, d.Components.Matchers...)
	out = append(out, d.Components.Site...)
	return out
}

func idsOf(comps []api.MgmtComponent) []uuid.UUID {
	out := make([]uuid.UUID, len(comps))
	for i, c := range comps {
		out[i] = uuid.UUID(c.Id)
	}
	return out
}
