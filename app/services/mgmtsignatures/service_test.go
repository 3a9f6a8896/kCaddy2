package mgmtsignatures

import (
	"context"
	"sync"
	"testing"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSource struct {
	mu      sync.Mutex
	fps     []globallogger.Fingerprint
	err     error
	block   chan struct{}
	started chan struct{}
}

func (f *fakeSource) DistinctFingerprints(ctx context.Context) ([]globallogger.Fingerprint, error) {
	if f.started != nil {
		select {
		case <-f.started:
		default:
			close(f.started)
		}
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := make([]globallogger.Fingerprint, len(f.fps))
	copy(out, f.fps)
	return out, nil
}

func harness(t *testing.T, src FingerprintSource) (*Service, *MemCatalog) {
	t.Helper()
	cat := NewMemCatalog()
	svc := New(Deps{
		Catalog: cat,
		Source:  src,
		Now:     func() time.Time { return time.Date(2026, 9, 14, 15, 0, 0, 0, time.UTC) },
	})
	return svc, cat
}

func TestList_NilCatalogEmptySafe(t *testing.T) {
	t.Parallel()
	svc := New(Deps{})
	list, err := svc.List(t.Context(), api.ListMgmtSignaturesParams{})
	require.NoError(t, err)
	assert.Empty(t, list.Data)
	assert.EqualValues(t, 100, list.Limit)
	assert.Nil(t, list.NextCursor)
}

func TestList_InvalidCursorNilCatalog(t *testing.T) {
	t.Parallel()
	svc := New(Deps{})
	for _, raw := range []string{"not-a-cursor", "cur1.MQ", "sig1.???"} {
		cur := api.Cursor(raw)
		_, err := svc.List(t.Context(), api.ListMgmtSignaturesParams{Cursor: &cur})
		require.ErrorIs(t, err, ErrInvalidCursor, raw)
	}
}

func TestList_ClampsLimitAndKeyset(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	for i := 0; i < 3; i++ {
		_, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
			Kind:  api.MgmtSignatureKindIp,
			Value: "10.0.0." + string(rune('1'+i)),
		})
		require.NoError(t, err)
	}
	lim := api.MgmtSignatureLimit(1)
	page, err := svc.List(t.Context(), api.ListMgmtSignaturesParams{Limit: &lim})
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	require.NotNil(t, page.NextCursor)
	assert.True(t, len(*page.NextCursor) > 5 && (*page.NextCursor)[:5] == cursorPrefix)

	over := api.MgmtSignatureLimit(999)
	big, err := svc.List(t.Context(), api.ListMgmtSignaturesParams{Limit: &over})
	require.NoError(t, err)
	assert.EqualValues(t, 500, big.Limit)
}

func TestCreate_DuplicateLiveConflict(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	body := api.MgmtSignatureCreate{Kind: api.MgmtSignatureKindIp, Value: "10.0.0.1"}
	first, err := svc.Create(t.Context(), body)
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureOriginManual, first.Origin)
	assert.Equal(t, api.MgmtSignatureVerdictGood, first.Verdict)
	assert.Equal(t, api.MgmtSignatureModeNotDetect, first.Mode)
	require.NotNil(t, first.ClientValue)
	assert.Equal(t, "10.0.0.1", *first.ClientValue)
	_, err = svc.Create(t.Context(), body)
	require.ErrorIs(t, err, ErrConflict)
}

func TestDelete_TombstoneIsSuccess(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{Kind: api.MgmtSignatureKindIp, Value: "10.0.0.9"})
	require.NoError(t, err)
	id := uuid.UUID(created.Id)
	require.NoError(t, svc.Delete(t.Context(), id))
	require.NoError(t, svc.Delete(t.Context(), id))
	_, err = svc.Get(t.Context(), id)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestIngest_A023EmptyOverrideSkipped(t *testing.T) {
	t.Parallel()
	src := &fakeSource{fps: []globallogger.Fingerprint{
		{Kind: globallogger.KindIP, Value: "10.0.0.1", LastSeenAt: time.Now().UTC(), LastSeenSite: "a"},
		{Kind: globallogger.KindJA4, Value: "", JA4Overridden: true, JA4OverrideHeader: "CloudFront-Viewer-JA4-Fingerprint"},
	}}
	svc, _ := harness(t, src)
	res, err := svc.Ingest(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.UpsertedCount)
	assert.EqualValues(t, 1, res.SkippedCount)
	list, err := svc.List(t.Context(), api.ListMgmtSignaturesParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	assert.Equal(t, api.MgmtSignatureKindIp, list.Data[0].Kind)
}

func TestIngest_InvalidJA4Skipped(t *testing.T) {
	t.Parallel()
	src := &fakeSource{fps: []globallogger.Fingerprint{
		{Kind: globallogger.KindJA4, Value: "t13d_LOCAL_FROM_TX"},
		{Kind: globallogger.KindJA4, Value: "ge11nn010000_aaaaaaaaaaaa_bbbbbbbbbbbb"},
		{Kind: globallogger.KindUA, Value: "curl/8.0"},
	}}
	svc, _ := harness(t, src)
	res, err := svc.Ingest(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.UpsertedCount)
	assert.EqualValues(t, 2, res.SkippedCount)
}

func TestIngest_RestoreKeepsID(t *testing.T) {
	t.Parallel()
	svc, cat := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{Kind: api.MgmtSignatureKindIp, Value: "192.0.2.1"})
	require.NoError(t, err)
	id := uuid.UUID(created.Id)
	require.NoError(t, svc.Delete(t.Context(), id))

	src := &fakeSource{fps: []globallogger.Fingerprint{
		{Kind: globallogger.KindIP, Value: "192.0.2.1", LastSeenAt: time.Date(2026, 9, 14, 16, 0, 0, 0, time.UTC), LastSeenSite: "restored"},
	}}
	ing := New(Deps{Catalog: cat, Source: src, Now: svc.now})
	res, err := ing.Ingest(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.UpsertedCount)
	assert.EqualValues(t, 1, res.RestoredCount)
	got, err := svc.Get(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, id, uuid.UUID(got.Id))
	assert.EqualValues(t, 2, got.SeenCount)
	require.NotNil(t, got.LastSeenSite)
	assert.Equal(t, "restored", *got.LastSeenSite)
}

func TestIngest_ManualLabelsSurvive(t *testing.T) {
	t.Parallel()
	bad := api.MgmtSignatureVerdictBad
	detect := api.MgmtSignatureModeDetectOnly
	svc, cat := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{
		Kind:    api.MgmtSignatureKindUa,
		Value:   "BadBot/1.0",
		Verdict: &bad,
		Mode:    &detect,
	})
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureVerdictBad, created.Verdict)
	assert.Equal(t, api.MgmtSignatureModeDetectOnly, created.Mode)
	assert.Equal(t, api.MgmtSignatureOriginManual, created.Origin)

	src := &fakeSource{fps: []globallogger.Fingerprint{
		{Kind: globallogger.KindUA, Value: "BadBot/1.0", LastSeenAt: time.Now().UTC(), LastSeenSite: "edge"},
	}}
	ing := New(Deps{Catalog: cat, Source: src, Now: svc.now})
	_, err = ing.Ingest(t.Context())
	require.NoError(t, err)
	got, err := svc.Get(t.Context(), uuid.UUID(created.Id))
	require.NoError(t, err)
	assert.Equal(t, api.MgmtSignatureVerdictBad, got.Verdict)
	assert.Equal(t, api.MgmtSignatureModeDetectOnly, got.Mode)
	assert.Equal(t, api.MgmtSignatureOriginManual, got.Origin)
	assert.EqualValues(t, 2, got.SeenCount)
}

func TestIngest_JA4SplitAndDefaults(t *testing.T) {
	t.Parallel()
	const ja4 = "t13d1516h2_8daaf6152771_b18636ce12ae"
	src := &fakeSource{fps: []globallogger.Fingerprint{
		{Kind: globallogger.KindJA4, Value: ja4, LastSeenAt: time.Now().UTC(), LastSeenSite: "s", JA4Overridden: true, JA4OverrideHeader: "CF-JA4"},
	}}
	svc, _ := harness(t, src)
	res, err := svc.Ingest(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 1, res.UpsertedCount)
	list, err := svc.List(t.Context(), api.ListMgmtSignaturesParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	row := list.Data[0]
	assert.Equal(t, api.MgmtSignatureKindJa4, row.Kind)
	assert.Equal(t, api.MgmtSignatureVerdictGood, row.Verdict)
	assert.Equal(t, api.MgmtSignatureModeNotDetect, row.Mode)
	assert.Equal(t, api.MgmtSignatureOriginIngest, row.Origin)
	require.NotNil(t, row.Ja4A)
	assert.Equal(t, "t13d1516h2", *row.Ja4A)
	require.NotNil(t, row.Ja4B)
	assert.Equal(t, "8daaf6152771", *row.Ja4B)
	require.NotNil(t, row.Ja4C)
	assert.Equal(t, "b18636ce12ae", *row.Ja4C)
	assert.True(t, row.Ja4Overridden)
	got, err := svc.Get(t.Context(), uuid.UUID(row.Id))
	require.NoError(t, err)
	require.NotNil(t, got.Ja4OverrideHeader)
	assert.Equal(t, "CF-JA4", *got.Ja4OverrideHeader)
	require.NotNil(t, got.ClientValue)
	assert.Equal(t, ja4, *got.ClientValue)
}

func TestIngest_ErrNotBuiltAndOverlap(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, &fakeSource{err: globallogger.ErrNotBuilt})
	_, err := svc.Ingest(t.Context())
	require.ErrorIs(t, err, ErrDuckDBRequired)

	nilSrc := New(Deps{Catalog: NewMemCatalog()})
	_, err = nilSrc.Ingest(t.Context())
	require.ErrorIs(t, err, ErrDuckDBRequired)

	block := make(chan struct{})
	started := make(chan struct{})
	src := &fakeSource{block: block, started: started, fps: []globallogger.Fingerprint{
		{Kind: globallogger.KindIP, Value: "10.1.1.1"},
	}}
	cat := NewMemCatalog()
	ing := New(Deps{Catalog: cat, Source: src})
	errCh := make(chan error, 1)
	go func() {
		_, e := ing.Ingest(context.Background())
		errCh <- e
	}()
	<-started
	_, overlap := ing.Ingest(context.Background())
	require.ErrorIs(t, overlap, ErrIngestInProgress)
	close(block)
	require.NoError(t, <-errCh)
}

func TestIngest_EmptySourceHonestZero(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, &fakeSource{})
	res, err := svc.Ingest(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 0, res.UpsertedCount)
}

func TestCreate_TombstoneRestoreKeepsID(t *testing.T) {
	t.Parallel()
	svc, _ := harness(t, nil)
	created, err := svc.Create(t.Context(), api.MgmtSignatureCreate{Kind: api.MgmtSignatureKindIp, Value: "198.51.100.1"})
	require.NoError(t, err)
	id := uuid.UUID(created.Id)
	require.NoError(t, svc.Delete(t.Context(), id))
	again, err := svc.Create(t.Context(), api.MgmtSignatureCreate{Kind: api.MgmtSignatureKindIp, Value: "198.51.100.1"})
	require.NoError(t, err)
	assert.Equal(t, id, uuid.UUID(again.Id))
}
