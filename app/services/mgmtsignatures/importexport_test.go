package mgmtsignatures

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type importItem = struct {
	ClientValue *string                   `json:"client_value,omitempty"`
	Deleted     *bool                     `json:"deleted,omitempty"`
	Kind        api.MgmtSignatureKind     `json:"kind"`
	Mode        *api.MgmtSignatureMode    `json:"mode,omitempty"`
	Origin      *api.MgmtSignatureOrigin  `json:"origin,omitempty"`
	Value       string                    `json:"value"`
	Verdict     *api.MgmtSignatureVerdict `json:"verdict,omitempty"`
}

func importReq(items ...importItem) api.MgmtSignatureImportRequest {
	return api.MgmtSignatureImportRequest{
		SchemaVersion: api.MgmtSignatureImportRequestSchemaVersionN1,
		Items:         items,
	}
}

func liveItem(kind api.MgmtSignatureKind, value string) importItem {
	return importItem{Kind: kind, Value: value}
}

func TestExport_NilCatalogEmptySafe(t *testing.T) {
	t.Parallel()
	svc := New(Deps{})
	page, err := svc.ExportPage(t.Context(), api.ExportMgmtSignaturesParams{})
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureExportPageSchemaVersionN1, page.SchemaVersion)
	assert.Empty(t, page.Data)
	assert.EqualValues(t, 100, page.Limit)
	assert.Nil(t, page.NextCursor)

	_, err = svc.ExportOne(t.Context(), uuid.Must(uuid.NewV7()))
	require.ErrorIs(t, err, ErrNotFound)
}

func TestExport_InvalidCursor(t *testing.T) {
	t.Parallel()
	svc := New(Deps{})
	for _, raw := range []string{"not-a-cursor", "cur1.MQ", "sig1.???"} {
		cur := api.Cursor(raw)
		_, err := svc.ExportPage(t.Context(), api.ExportMgmtSignaturesParams{Cursor: &cur})
		require.ErrorIs(t, err, ErrInvalidCursor, raw)
	}
}

func TestExport_RoundTripJSONAndMemberships(t *testing.T) {
	t.Parallel()
	svc, cat := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
		Kind:  api.MgmtSignatureKindIp,
		Value: "203.0.113.10",
	})
	require.NoError(t, err)
	now := svc.clock()
	srcID := uuid.Must(uuid.NewV7())
	_, err = cat.InsertSignatureListSource(t.Context(), gen.InsertSignatureListSourceParams{
		ID:              srcID,
		ModuleID:        "e2e-ip-blacklist",
		Kind:            "list",
		Target:          "ip",
		Role:            "blacklist",
		SourceType:      "file",
		IfModifiedSince: true,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	require.NoError(t, err)
	require.NoError(t, cat.UpsertSignatureMembership(t.Context(), gen.UpsertSignatureMembershipParams{
		SignatureID: uuid.UUID(created.Id),
		SourceID:    srcID,
		Role:        "blacklist",
		CreatedAt:   now,
	}))

	doc, err := svc.ExportOne(t.Context(), uuid.UUID(created.Id))
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureExportSchemaVersionN1, doc.SchemaVersion)
	assert.Equal(t, "203.0.113.10", doc.Signature.Value)
	require.NotNil(t, doc.Memberships)
	require.Len(t, *doc.Memberships, 1)
	require.NotNil(t, doc.ModuleIds)
	assert.Contains(t, *doc.ModuleIds, "e2e-ip-blacklist")

	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	blob := string(raw)
	assert.NotContains(t, blob, "GeoLite2")
	assert.NotContains(t, strings.ToLower(blob), ".mmdb")
	assert.NotContains(t, blob, "secrets/")
	assert.NotContains(t, blob, "maxmind")

	lim := api.MgmtSignatureLimit(1)
	page, err := svc.ExportPage(t.Context(), api.ExportMgmtSignaturesParams{Limit: &lim})
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	assert.Equal(t, api.MgmtSignatureExportPageSchemaVersionN1, page.SchemaVersion)

	cloned := New(Deps{Catalog: NewMemCatalog(), Now: svc.now})
	item := liveItem(api.MgmtSignatureKindIp, doc.Signature.Value)
	item.Verdict = &doc.Signature.Verdict
	item.Mode = &doc.Signature.Mode
	res, err := cloned.Import(t.Context(), importReq(item))
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.ImportedCount)
	list, err := cloned.List(t.Context(), api.ListMgmtSignaturesParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	assert.Equal(t, "203.0.113.10", list.Data[0].Value)
}

func TestImport_IdempotentDoesNotDuplicate(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	req := importReq(liveItem(api.MgmtSignatureKindUa, "curl/8.0"))
	first, err := svc.Import(t.Context(), req)
	require.NoError(t, err)
	assert.EqualValues(t, 1, first.ImportedCount)
	second, err := svc.Import(t.Context(), req)
	require.NoError(t, err)
	list, err := svc.List(t.Context(), api.ListMgmtSignaturesParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	assert.Equal(t, api.MgmtSignatureOriginImport, list.Data[0].Origin)
	assert.EqualValues(t, 0, second.DeletedCount)
}

func TestImport_TombstoneAndRestoreKeepsID(t *testing.T) {
	t.Parallel()
	svc, cat := harness(t, nil)
	now := svc.clock()
	id := uuid.Must(uuid.NewV7())
	_, err := cat.InsertSignature(t.Context(), gen.InsertSignatureParams{
		ID:          id,
		Kind:        "ip",
		Value:       "198.51.100.8",
		ClientValue: nullString("198.51.100.8"),
		Verdict:     verdictGood,
		Mode:        modeNotDetect,
		Origin:      originIngest,
		FirstSeenAt: now,
		LastSeenAt:  now,
		SeenCount:   1,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	require.NoError(t, err)

	deleted := true
	tomb := liveItem(api.MgmtSignatureKindIp, "198.51.100.8")
	tomb.Deleted = &deleted
	res, err := svc.Import(t.Context(), importReq(tomb))
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.DeletedCount)
	_, err = svc.Get(t.Context(), id)
	require.ErrorIs(t, err, ErrNotFound)

	res, err = svc.Import(t.Context(), importReq(liveItem(api.MgmtSignatureKindIp, "198.51.100.8")))
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.ImportedCount)
	got, err := svc.Get(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, id, uuid.UUID(got.Id))
}

func TestImport_ManualSkipTombstoneAndLabels(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	bad := api.MgmtSignatureVerdictBad
	detect := api.MgmtSignatureModeDetectOnly
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
		Kind:    api.MgmtSignatureKindIp,
		Value:   "192.0.2.55",
		Verdict: &bad,
		Mode:    &detect,
	})
	require.NoError(t, err)

	deleted := true
	good := api.MgmtSignatureVerdictGood
	tomb := liveItem(api.MgmtSignatureKindIp, "192.0.2.55")
	tomb.Deleted = &deleted
	tomb.Verdict = &good
	res, err := svc.Import(t.Context(), importReq(tomb))
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.SkippedCount)
	assert.EqualValues(t, 0, res.DeletedCount)

	live := liveItem(api.MgmtSignatureKindIp, "192.0.2.55")
	live.Verdict = &good
	res, err = svc.Import(t.Context(), importReq(live))
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.SkippedCount)

	got, err := svc.Get(t.Context(), uuid.UUID(created.Id))
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureOriginManual, got.Origin)
	assert.Equal(t, api.MgmtSignatureVerdictBad, got.Verdict)
	assert.Equal(t, api.MgmtSignatureModeDetectOnly, got.Mode)
}

func TestImport_RejectsMoreThan100Items(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	items := make([]importItem, 101)
	for i := range items {
		items[i] = liveItem(api.MgmtSignatureKindIp, fmt.Sprintf("10.200.%d.%d", i/256, i%256))
	}
	_, err := svc.Import(t.Context(), importReq(items...))
	require.ErrorIs(t, err, ErrPayloadTooLarge)
}

func TestExportPage_KeysetCursor(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	for i := 0; i < 3; i++ {
		_, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
			Kind:  api.MgmtSignatureKindIp,
			Value: fmt.Sprintf("10.1.0.%d", i+1),
		})
		require.NoError(t, err)
	}
	lim := api.MgmtSignatureLimit(1)
	page, err := svc.ExportPage(t.Context(), api.ExportMgmtSignaturesParams{Limit: &lim})
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	require.NotNil(t, page.NextCursor)
	assert.True(t, strings.HasPrefix(*page.NextCursor, cursorPrefix))

	cur := api.Cursor(*page.NextCursor)
	page2, err := svc.ExportPage(t.Context(), api.ExportMgmtSignaturesParams{Limit: &lim, Cursor: &cur})
	require.NoError(t, err)
	require.Len(t, page2.Data, 1)
	assert.NotEqual(t, page.Data[0].Signature.Id, page2.Data[0].Signature.Id)
}
