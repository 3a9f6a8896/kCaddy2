package mgmtsignatures

import (
	"database/sql"
	"testing"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPatch_VerdictFlipAppendsManualEvent(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
		Kind:  api.MgmtSignatureKindIp,
		Value: "198.51.100.20",
	})
	require.NoError(t, err)
	id := uuid.UUID(created.Id)
	bad := api.MgmtSignatureVerdictBad
	_, err = svc.Patch(t.Context(), id, api.MgmtSignaturePatch{Verdict: &bad})
	require.NoError(t, err)

	list, err := svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	assert.Equal(t, api.MgmtSignatureOriginManual, list.Data[0].Origin)
	require.NotNil(t, list.Data[0].PreviousVerdict)
	assert.Equal(t, "good", *list.Data[0].PreviousVerdict)
	assert.Equal(t, api.MgmtSignatureVerdictBad, list.Data[0].Verdict)
}

func TestPatch_ModeOnlyAppendsNoEvent(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
		Kind:  api.MgmtSignatureKindIp,
		Value: "198.51.100.21",
	})
	require.NoError(t, err)
	id := uuid.UUID(created.Id)
	mode := api.MgmtSignatureModeDetectOnly
	_, err = svc.Patch(t.Context(), id, api.MgmtSignaturePatch{Mode: &mode})
	require.NoError(t, err)
	list, err := svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{})
	require.NoError(t, err)
	assert.Empty(t, list.Data)
}

func TestImport_VerdictFlipAppendsImportEventAndStampsOrigin(t *testing.T) {
	t.Parallel()
	svc, cat := harness(t, nil)
	id := uuid.Must(uuid.NewV7())
	now := svc.clock()
	_, err := cat.InsertSignature(t.Context(), gen.InsertSignatureParams{
		ID: id, Kind: "ua", Value: "FlipIngest/1.0", Verdict: "good", Mode: "not_detect",
		Origin: originIngest, FirstSeenAt: now, LastSeenAt: now, SeenCount: 1, CreatedAt: now, UpdatedAt: now,
	})
	require.NoError(t, err)
	bad := api.MgmtSignatureVerdictBad
	res, err := svc.Import(t.Context(), importReq(importItem{
		Kind: api.MgmtSignatureKindUa, Value: "FlipIngest/1.0", Verdict: &bad,
	}))
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.ImportedCount)

	row, err := cat.GetSignatureByID(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, originImport, row.Origin)
	assert.Equal(t, verdictBad, row.Verdict)

	list, err := svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	assert.Equal(t, api.MgmtSignatureOriginImport, list.Data[0].Origin)
	require.NotNil(t, list.Data[0].PreviousVerdict)
	assert.Equal(t, "good", *list.Data[0].PreviousVerdict)
}

func TestListEvents_KeysetAndInvalidCursor(t *testing.T) {
	t.Parallel()
	svc, cat := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
		Kind: api.MgmtSignatureKindIp, Value: "198.51.100.22",
	})
	require.NoError(t, err)
	id := uuid.UUID(created.Id)
	now := svc.clock()
	for i := 0; i < 3; i++ {
		eid := uuid.Must(uuid.NewV7())
		_, err := cat.InsertSignatureEvent(t.Context(), gen.InsertSignatureEventParams{
			ID: eid, SignatureID: id, Kind: "ip", Value: "198.51.100.22",
			Verdict: "bad", Origin: originManual,
			OccurredAt: now.Add(time.Duration(i) * time.Second), CreatedAt: now,
		})
		require.NoError(t, err)
	}
	lim := api.MgmtSignatureLimit(1)
	page, err := svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{Limit: &lim})
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	require.NotNil(t, page.NextCursor)
	assert.True(t, stringsHasPrefix(*page.NextCursor, eventCursorPrefix))

	c := api.Cursor(*page.NextCursor)
	page2, err := svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{
		Limit: &lim, Cursor: &c,
	})
	require.NoError(t, err)
	require.Len(t, page2.Data, 1)
	assert.NotEqual(t, page.Data[0].Id, page2.Data[0].Id)

	bad := api.Cursor("not-a-cursor")
	_, err = svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{Cursor: &bad})
	require.ErrorIs(t, err, ErrInvalidCursor)
	bad2 := api.Cursor("sig1.MQ")
	_, err = svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{Cursor: &bad2})
	require.ErrorIs(t, err, ErrInvalidCursor)
}

func TestListEvents_OmitsSoftDeleted(t *testing.T) {
	t.Parallel()
	svc, cat := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
		Kind: api.MgmtSignatureKindIp, Value: "198.51.100.23",
	})
	require.NoError(t, err)
	id := uuid.UUID(created.Id)
	now := svc.clock()
	liveID := uuid.Must(uuid.NewV7())
	deadID := uuid.Must(uuid.NewV7())
	_, err = cat.InsertSignatureEvent(t.Context(), gen.InsertSignatureEventParams{
		ID: liveID, SignatureID: id, Kind: "ip", Value: "198.51.100.23",
		Verdict: "bad", Origin: originManual, OccurredAt: now, CreatedAt: now,
	})
	require.NoError(t, err)
	_, err = cat.InsertSignatureEvent(t.Context(), gen.InsertSignatureEventParams{
		ID: deadID, SignatureID: id, Kind: "ip", Value: "198.51.100.23",
		Verdict: "bad", Origin: originManual, OccurredAt: now.Add(time.Second), CreatedAt: now,
		DeletedAt: sql.NullTime{Time: now, Valid: true},
	})
	require.NoError(t, err)
	list, err := svc.ListEvents(t.Context(), id, api.ListMgmtSignatureEventsParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	assert.Equal(t, liveID, uuid.UUID(list.Data[0].Id))
}

func TestListEvents_UnknownIDNotFound(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	_, err := svc.ListEvents(t.Context(), uuid.Must(uuid.NewV7()), api.ListMgmtSignatureEventsParams{})
	require.ErrorIs(t, err, ErrNotFound)
}

func stringsHasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
