package mgmtsignatures

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	sampleJA4     = "t13d1516h2_8daaf6152771_b0da82dd1658"
	sampleIP      = "203.0.113.9"
	sampleUA      = "curl/8"
	participating = "shop"
	bystander     = "blog"
)

type fakeMat struct {
	calls []string
}

func (f *fakeMat) RequestAsync(reason string) {
	f.calls = append(f.calls, reason)
}

func sampleLine(uri, ip, ua, ja4 string) string {
	if ip == "" {
		ip = sampleIP
	}
	if ua == "" {
		ua = sampleUA
	}
	payload := map[string]any{
		"transaction": map[string]any{
			"timestamp": "2026-08-03T12:00:00Z",
			"client_ip": ip,
			"unique_id": "tx-1",
			"request": map[string]any{
				"method": "GET",
				"uri":    uri,
				"headers": map[string]any{
					"User-Agent": []any{ua},
					"Host":       []any{"example.com"},
					"Ja4":        []any{ja4},
				},
			},
			"response": map[string]any{"http_status": 200},
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func participatingDoc() *caddyconfig.Document {
	hp := caddyconfig.DefaultHoneypotConfig()
	hp.Sites = []string{participating}
	return &caddyconfig.Document{
		Honeypot: &hp,
		Sites: []caddyconfig.SiteConfig{
			{Sitename: participating},
			{Sitename: bystander},
		},
	}
}

func sitesAllDoc() *caddyconfig.Document {
	hp := caddyconfig.DefaultHoneypotConfig()
	hp.SitesAll = true
	return &caddyconfig.Document{Honeypot: &hp}
}

func writeJSONL(t *testing.T, dir, site string, lines ...string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o750))
	path := filepath.Join(dir, site+".jsonl")
	var body string
	for _, line := range lines {
		body += line + "\n"
	}
	require.NoError(t, os.WriteFile(path, []byte(body), 0o640))
	return path
}

func newTestTailer(t *testing.T, cat *MemCatalog, logDir string, doc *caddyconfig.Document, mat *fakeMat) *Tailer {
	t.Helper()
	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	return NewTailer(TailerDeps{
		Catalog:      cat,
		LogDir:       logDir,
		Document:     doc,
		Materializer: mat,
		Now:          func() time.Time { return now },
	})
}

func liveByKind(t *testing.T, cat *MemCatalog) map[string]gen.Signature {
	t.Helper()
	rows, err := cat.ListLiveSignatures(t.Context(), gen.ListLiveSignaturesParams{PageLimit: 100})
	require.NoError(t, err)
	out := map[string]gen.Signature{}
	for _, row := range rows {
		got, err := cat.GetSignatureByID(t.Context(), row.ID)
		require.NoError(t, err)
		out[row.Kind] = got
	}
	return out
}

func eventsFor(t *testing.T, cat *MemCatalog, id uuid.UUID) []gen.SignatureEvent {
	t.Helper()
	rows, err := cat.ListSignatureEvents(t.Context(), gen.ListSignatureEventsParams{SignatureID: id, PageLimit: 50})
	require.NoError(t, err)
	return rows
}

func seedSig(t *testing.T, cat *MemCatalog, kind, value, verdict, origin string, seen int64) gen.Signature {
	t.Helper()
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	id := uuid.Must(uuid.NewV7())
	row, err := cat.InsertSignature(t.Context(), gen.InsertSignatureParams{
		ID: id, Kind: kind, Value: value, Verdict: verdict, Mode: modeNotDetect,
		Origin: origin, FirstSeenAt: now, LastSeenAt: now, SeenCount: seen,
		CreatedAt: now, UpdatedAt: now,
	})
	require.NoError(t, err)
	return row
}

func TestTailerTestCase(t *testing.T) {
	type checkFn func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer)

	cases := []struct {
		name  string
		doc   *caddyconfig.Document
		setup func(t *testing.T, cat *MemCatalog, logDir string)
		check checkFn
	}{
		{
			name: "ordinary line any site including non-participating is good ingest no event",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				line := sampleLine("/", sampleIP, sampleUA, sampleJA4)
				writeJSONL(t, logDir, participating, line)
				writeJSONL(t, logDir, bystander, line)
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				assert.Equal(t, 0, stats.Bad)
				assert.Equal(t, 0, stats.Events)
				assert.Greater(t, stats.Good, 0)
				assert.Empty(t, mat.calls)
				for _, site := range []string{participating, bystander} {
					_ = site
				}
				byKind := liveByKind(t, cat)
				require.Contains(t, byKind, "ip")
				assert.Equal(t, verdictGood, byKind["ip"].Verdict)
				assert.Equal(t, originIngest, byKind["ip"].Origin)
				assert.Equal(t, verdictGood, byKind["ua"].Verdict)
				assert.Equal(t, originIngest, byKind["ua"].Origin)
				assert.Equal(t, verdictGood, byKind["ja4"].Verdict)
				assert.Empty(t, eventsFor(t, cat, byKind["ip"].ID))
				assert.Empty(t, eventsFor(t, cat, byKind["ua"].ID))
				assert.Empty(t, eventsFor(t, cat, byKind["ja4"].ID))
			},
		},
		{
			name: "honeypot paths on participating site are bad plus one event per kind",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, participating,
					sampleLine("/honeypot", "198.51.100.10", "BadUA/1", sampleJA4),
					sampleLine("/honeypot/x?y=1", "198.51.100.11", "BadUA/2", sampleJA4),
				)
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				assert.Greater(t, stats.Bad, 0)
				assert.Equal(t, 1, len(mat.calls), "Bad>0 calls RequestAsync once")
				rows, err := cat.ListLiveSignatures(t.Context(), gen.ListLiveSignaturesParams{PageLimit: 100})
				require.NoError(t, err)
				require.Len(t, rows, 5) // 2 ip + 2 ua + 1 shared ja4
				var eventful int
				for _, row := range rows {
					assert.Equal(t, verdictBad, row.Verdict, row.Value)
					assert.Equal(t, originHoneypot, row.Origin, row.Value)
					ev := eventsFor(t, cat, row.ID)
					require.NotEmpty(t, ev, row.Value)
					eventful += len(ev)
					for _, e := range ev {
						require.True(t, e.Site.Valid)
						assert.Equal(t, participating, e.Site.String)
						require.True(t, e.Path.Valid)
						assert.True(t, e.Path.String == "/honeypot" || e.Path.String == "/honeypot/x", e.Path.String)
					}
				}
				assert.GreaterOrEqual(t, eventful, 5)
			},
		},
		{
			name: "same honeypot paths on non-participating stay good ingest",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, bystander,
					sampleLine("/honeypot", sampleIP, sampleUA, sampleJA4),
					sampleLine("/honeypot/x?y=1", sampleIP, "other/1", sampleJA4),
				)
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				assert.Equal(t, 0, stats.Bad)
				assert.Empty(t, mat.calls)
				rows, err := cat.ListLiveSignatures(t.Context(), gen.ListLiveSignaturesParams{PageLimit: 100})
				require.NoError(t, err)
				for _, row := range rows {
					assert.Equal(t, verdictGood, row.Verdict, row.Value)
					assert.Equal(t, originIngest, row.Origin, row.Value)
					assert.Empty(t, eventsFor(t, cat, row.ID), row.Value)
				}
			},
		},
		{
			name: "existing good ingest hit on trigger becomes bad with previous_verdict good",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				seedSig(t, cat, "ua", sampleUA, verdictGood, originIngest, 3)
				writeJSONL(t, logDir, participating, sampleLine("/honeypot", sampleIP, sampleUA, ""))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				row, err := cat.GetSignatureByKindValue(t.Context(), gen.GetSignatureByKindValueParams{Kind: "ua", Value: sampleUA})
				require.NoError(t, err)
				assert.Equal(t, verdictBad, row.Verdict)
				assert.Equal(t, originHoneypot, row.Origin)
				assert.EqualValues(t, 4, row.SeenCount)
				ev := eventsFor(t, cat, row.ID)
				require.Len(t, ev, 1)
				require.True(t, ev[0].PreviousVerdict.Valid)
				assert.Equal(t, verdictGood, ev[0].PreviousVerdict.String)
			},
		},
		{
			name: "existing manual good hit on trigger keeps verdict and origin, no event",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				seedSig(t, cat, "ua", sampleUA, verdictGood, originManual, 2)
				writeJSONL(t, logDir, participating, sampleLine("/honeypot", sampleIP, sampleUA, ""))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				row, err := cat.GetSignatureByKindValue(t.Context(), gen.GetSignatureByKindValueParams{Kind: "ua", Value: sampleUA})
				require.NoError(t, err)
				assert.Equal(t, verdictGood, row.Verdict)
				assert.Equal(t, originManual, row.Origin)
				assert.EqualValues(t, 3, row.SeenCount)
				assert.Empty(t, eventsFor(t, cat, row.ID))
			},
		},
		{
			name: "existing bad on ordinary path stays bad seen_count plus one",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				seedSig(t, cat, "ip", sampleIP, verdictBad, originHoneypot, 5)
				writeJSONL(t, logDir, participating, sampleLine("/", sampleIP, sampleUA, ""))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				row, err := cat.GetSignatureByKindValue(t.Context(), gen.GetSignatureByKindValueParams{Kind: "ip", Value: sampleIP})
				require.NoError(t, err)
				assert.Equal(t, verdictBad, row.Verdict)
				assert.Equal(t, originHoneypot, row.Origin)
				assert.EqualValues(t, 6, row.SeenCount)
			},
		},
		{
			name: "empty and invalid JA4 skipped",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, participating,
					sampleLine("/", "203.0.113.20", "EmptyJA4/1", ""),
					sampleLine("/", "203.0.113.21", "BadJA4/1", "not-a-ja4"),
				)
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				rows, err := cat.ListLiveSignatures(t.Context(), gen.ListLiveSignaturesParams{
					Kind: sql.NullString{String: "ja4", Valid: true}, PageLimit: 20,
				})
				require.NoError(t, err)
				assert.Empty(t, rows)
				all, err := cat.ListLiveSignatures(t.Context(), gen.ListLiveSignaturesParams{PageLimit: 20})
				require.NoError(t, err)
				for _, row := range all {
					assert.NotEqual(t, "ja4", row.Kind)
					assert.NotContains(t, row.Value, "ge11_")
				}
			},
		},
		{
			name: "uncategorized honeypot-bad only when sites all",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, "uncategorized", sampleLine("/honeypot", "203.0.113.30", "Uncat/1", sampleJA4))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				assert.Equal(t, 0, stats.Bad)
				byKind := liveByKind(t, cat)
				assert.Equal(t, verdictGood, byKind["ua"].Verdict)
				assert.Equal(t, originIngest, byKind["ua"].Origin)
			},
		},
		{
			name: "uncategorized honeypot-bad when sites all",
			doc:  sitesAllDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, "uncategorized", sampleLine("/honeypot", "203.0.113.31", "UncatAll/1", sampleJA4))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				assert.Greater(t, stats.Bad, 0)
				byKind := liveByKind(t, cat)
				assert.Equal(t, verdictBad, byKind["ua"].Verdict)
				assert.Equal(t, originHoneypot, byKind["ua"].Origin)
			},
		},
		{
			name: "malformed line skipped and counted",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, participating, "{not-json", sampleLine("/", sampleIP, sampleUA, sampleJA4))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				assert.GreaterOrEqual(t, stats.Skipped, 1)
				assert.Greater(t, stats.Good, 0)
			},
		},
		{
			name: "partial last line leaves cursor at fragment start",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				complete := sampleLine("/", sampleIP, sampleUA, sampleJA4) + "\n"
				fragment := `{"transaction":{"timestamp":"2026-08-03T12:00:00Z"`
				require.NoError(t, os.MkdirAll(logDir, 0o750))
				require.NoError(t, os.WriteFile(filepath.Join(logDir, participating+".jsonl"), []byte(complete+fragment), 0o640))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				cur, err := cat.GetSignatureTailCursor(t.Context(), participating)
				require.NoError(t, err)
				complete := sampleLine("/", sampleIP, sampleUA, sampleJA4) + "\n"
				assert.EqualValues(t, len(complete), cur.ByteOffset)
			},
		},
		{
			name: "truncated file smaller than offset rereads from zero",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, participating, sampleLine("/", sampleIP, "First/1", sampleJA4))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				cur, err := cat.GetSignatureTailCursor(t.Context(), participating)
				require.NoError(t, err)
				require.Greater(t, cur.ByteOffset, int64(0))
				short := `{"transaction":{"timestamp":"2026-08-03T12:00:00Z","client_ip":"203.0.113.40","unique_id":"tx-t","request":{"method":"GET","uri":"/","headers":{"User-Agent":["Trunc/1"]}}}}` + "\n"
				require.Less(t, int64(len(short)), cur.ByteOffset)
				require.NoError(t, os.WriteFile(filepath.Join(logDir, participating+".jsonl"), []byte(short), 0o640))
				stats2, err := tailer.RunOnce(t.Context())
				require.NoError(t, err)
				assert.Greater(t, stats2.Upserts, 0)
				row, err := cat.GetSignatureByKindValue(t.Context(), gen.GetSignatureByKindValueParams{Kind: "ua", Value: "Trunc/1"})
				require.NoError(t, err)
				assert.Equal(t, verdictGood, row.Verdict)
			},
		},
		{
			name: "inode change resets offset to zero",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, participating, sampleLine("/", sampleIP, "Inode1/1", sampleJA4))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				path := filepath.Join(logDir, participating+".jsonl")
				cur, err := cat.GetSignatureTailCursor(t.Context(), participating)
				require.NoError(t, err)
				require.NotZero(t, cur.Inode)
				require.NoError(t, os.Remove(path))
				short := `{"transaction":{"timestamp":"2026-08-03T12:00:00Z","client_ip":"203.0.113.50","unique_id":"tx-i","request":{"method":"GET","uri":"/","headers":{"User-Agent":["Inode2/1"]}}}}` + "\n"
				require.NoError(t, os.WriteFile(path, []byte(short), 0o640))
				stats2, err := tailer.RunOnce(t.Context())
				require.NoError(t, err)
				assert.Greater(t, stats2.Upserts, 0)
				row, err := cat.GetSignatureByKindValue(t.Context(), gen.GetSignatureByKindValueParams{Kind: "ua", Value: "Inode2/1"})
				require.NoError(t, err)
				assert.Equal(t, "Inode2/1", row.Value)
			},
		},
		{
			name: "second RunOnce with no new lines is zero upserts",
			doc:  participatingDoc(),
			setup: func(t *testing.T, cat *MemCatalog, logDir string) {
				writeJSONL(t, logDir, participating, sampleLine("/", sampleIP, sampleUA, sampleJA4))
			},
			check: func(t *testing.T, cat *MemCatalog, stats TailStats, mat *fakeMat, logDir string, tailer *Tailer) {
				assert.Greater(t, stats.Upserts, 0)
				stats2, err := tailer.RunOnce(t.Context())
				require.NoError(t, err)
				assert.Equal(t, 0, stats2.Upserts)
				assert.Equal(t, 0, stats2.Good)
				assert.Equal(t, 0, stats2.Bad)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cat := NewMemCatalog()
			logDir := filepath.Join(t.TempDir(), "global-logger")
			if tc.setup != nil {
				tc.setup(t, cat, logDir)
			}
			mat := &fakeMat{}
			tailer := newTestTailer(t, cat, logDir, tc.doc, mat)
			stats, err := tailer.RunOnce(t.Context())
			require.NoError(t, err)
			tc.check(t, cat, stats, mat, logDir, tailer)
		})
	}
}

func TestTailer_InjectedUpsertFailureLeavesCursorUnchanged(t *testing.T) {
	cat := NewMemCatalog()
	logDir := filepath.Join(t.TempDir(), "global-logger")
	writeJSONL(t, logDir, participating, sampleLine("/", sampleIP, sampleUA, sampleJA4))
	tailer := newTestTailer(t, cat, logDir, participatingDoc(), &fakeMat{})
	_, err := tailer.RunOnce(t.Context())
	require.NoError(t, err)
	cur, err := cat.GetSignatureTailCursor(t.Context(), participating)
	require.NoError(t, err)
	offset := cur.ByteOffset
	require.Greater(t, offset, int64(0))

	f, err := os.OpenFile(filepath.Join(logDir, participating+".jsonl"), os.O_APPEND|os.O_WRONLY, 0o640)
	require.NoError(t, err)
	_, err = fmt.Fprintln(f, sampleLine("/", "203.0.113.60", "FailUA/1", sampleJA4))
	require.NoError(t, err)
	require.NoError(t, f.Close())

	cat.FailNextUpsert = errors.New("injected upsert failure")
	_, err = tailer.RunOnce(t.Context())
	require.Error(t, err)
	cur2, err := cat.GetSignatureTailCursor(t.Context(), participating)
	require.NoError(t, err)
	assert.Equal(t, offset, cur2.ByteOffset)
	_, err = cat.GetSignatureByKindValue(t.Context(), gen.GetSignatureByKindValueParams{Kind: "ua", Value: "FailUA/1"})
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestTailer_BadCallsRequestAsyncOnce_GoodNever(t *testing.T) {
	goodCat := NewMemCatalog()
	logDir := filepath.Join(t.TempDir(), "global-logger")
	writeJSONL(t, logDir, participating, sampleLine("/", sampleIP, sampleUA, sampleJA4))
	goodMat := &fakeMat{}
	goodTailer := newTestTailer(t, goodCat, logDir, participatingDoc(), goodMat)
	stats, err := goodTailer.RunOnce(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 0, stats.Bad)
	assert.Empty(t, goodMat.calls)

	badCat := NewMemCatalog()
	badDir := filepath.Join(t.TempDir(), "global-logger")
	writeJSONL(t, badDir, participating, sampleLine("/honeypot", "198.51.100.9", "HookUA/1", sampleJA4))
	badMat := &fakeMat{}
	badTailer := newTestTailer(t, badCat, badDir, participatingDoc(), badMat)
	stats, err = badTailer.RunOnce(t.Context())
	require.NoError(t, err)
	assert.Greater(t, stats.Bad, 0)
	assert.Equal(t, []string{"tailer"}, badMat.calls)
}

func TestRetention_AgedGoodIngestSoftDeletedOthersUntouched(t *testing.T) {
	cat := NewMemCatalog()
	now := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	old := now.Add(-40 * 24 * time.Hour)
	fresh := now.Add(-2 * 24 * time.Hour)
	insert := func(kind, value, verdict, origin string, seenAt time.Time) uuid.UUID {
		id := uuid.Must(uuid.NewV7())
		_, err := cat.InsertSignature(context.Background(), gen.InsertSignatureParams{
			ID: id, Kind: kind, Value: value, Verdict: verdict, Mode: modeNotDetect,
			Origin: origin, FirstSeenAt: seenAt, LastSeenAt: seenAt, SeenCount: 1,
			CreatedAt: seenAt, UpdatedAt: seenAt,
		})
		require.NoError(t, err)
		return id
	}
	agedIngest := insert("ip", "203.0.113.1", verdictGood, originIngest, old)
	manualGood := insert("ip", "203.0.113.2", verdictGood, originManual, old)
	importGood := insert("ua", "Import/1", verdictGood, originImport, old)
	badHoneypot := insert("ua", "BadHP/1", verdictBad, originHoneypot, old)
	freshIngest := insert("ja4", sampleJA4, verdictGood, originIngest, fresh)
	memberID := insert("ip", "203.0.113.3", verdictGood, originIngest, old)
	srcID := uuid.Must(uuid.NewV7())
	_, err := cat.InsertSignatureListSource(context.Background(), gen.InsertSignatureListSourceParams{
		ID: srcID, ModuleID: "mod-1", Kind: "ip", Target: "x", Role: "blacklist",
		SourceType: "inline", CreatedAt: now, UpdatedAt: now,
	})
	require.NoError(t, err)
	require.NoError(t, cat.UpsertSignatureMembership(context.Background(), gen.UpsertSignatureMembershipParams{
		SignatureID: memberID, SourceID: srcID, Role: "blacklist", CreatedAt: now,
	}))

	hp := caddyconfig.DefaultHoneypotConfig()
	r := NewRetention(RetentionDeps{Catalog: cat, Document: &caddyconfig.Document{Honeypot: &hp}, Now: func() time.Time { return now }})
	n, err := r.Run(context.Background())
	require.NoError(t, err)
	assert.Greater(t, n, int64(0))

	aged, err := cat.GetSignatureByID(context.Background(), agedIngest)
	require.NoError(t, err)
	assert.True(t, aged.DeletedAt.Valid)

	keep := []uuid.UUID{manualGood, importGood, badHoneypot, freshIngest, memberID}
	for _, id := range keep {
		row, err := cat.GetSignatureByID(context.Background(), id)
		require.NoError(t, err, id)
		assert.False(t, row.DeletedAt.Valid, row.Value)
	}
}

func TestRetention_HoneypotOverflowSoftDeletesOldest(t *testing.T) {
	cat := NewMemCatalog()
	now := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	var ids []uuid.UUID
	for i := 0; i < 3; i++ {
		id := uuid.Must(uuid.NewV7())
		seen := now.Add(time.Duration(i) * time.Hour)
		_, err := cat.InsertSignature(context.Background(), gen.InsertSignatureParams{
			ID: id, Kind: "ua", Value: fmt.Sprintf("Overflow/%d", i), Verdict: verdictBad, Mode: modeNotDetect,
			Origin: originHoneypot, FirstSeenAt: seen, LastSeenAt: seen, SeenCount: 1,
			CreatedAt: seen, UpdatedAt: seen,
		})
		require.NoError(t, err)
		ids = append(ids, id)
	}
	importID := uuid.Must(uuid.NewV7())
	_, err := cat.InsertSignature(context.Background(), gen.InsertSignatureParams{
		ID: importID, Kind: "ua", Value: "KeepImport/1", Verdict: verdictBad, Mode: modeNotDetect,
		Origin: originImport, FirstSeenAt: now.Add(-time.Hour), LastSeenAt: now.Add(-time.Hour), SeenCount: 1,
		CreatedAt: now, UpdatedAt: now,
	})
	require.NoError(t, err)

	hp := caddyconfig.DefaultHoneypotConfig()
	r := NewRetention(RetentionDeps{
		Catalog: cat, Document: &caddyconfig.Document{Honeypot: &hp},
		Now: func() time.Time { return now }, UACap: 2, IPCap: 20000, JA4Cap: 5000,
	})
	_, err = r.Run(context.Background())
	require.NoError(t, err)

	oldest, err := cat.GetSignatureByID(context.Background(), ids[0])
	require.NoError(t, err)
	assert.True(t, oldest.DeletedAt.Valid)
	newer, err := cat.GetSignatureByID(context.Background(), ids[2])
	require.NoError(t, err)
	assert.False(t, newer.DeletedAt.Valid)
	imp, err := cat.GetSignatureByID(context.Background(), importID)
	require.NoError(t, err)
	assert.False(t, imp.DeletedAt.Valid)
}

func TestRetention_AgedEventsSoftDeletedNoHardDelete(t *testing.T) {
	cat := NewMemCatalog()
	now := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	sig := seedSig(t, cat, "ua", "EventUA/1", verdictBad, originHoneypot, 1)
	old := now.Add(-40 * 24 * time.Hour)
	eid := uuid.Must(uuid.NewV7())
	_, err := cat.InsertSignatureEvent(context.Background(), gen.InsertSignatureEventParams{
		ID: eid, SignatureID: sig.ID, Kind: "ua", Value: "EventUA/1", Verdict: verdictBad,
		Origin: originHoneypot, OccurredAt: old, CreatedAt: old,
	})
	require.NoError(t, err)
	hp := caddyconfig.DefaultHoneypotConfig()
	r := NewRetention(RetentionDeps{Catalog: cat, Document: &caddyconfig.Document{Honeypot: &hp}, Now: func() time.Time { return now }})
	_, err = r.Run(context.Background())
	require.NoError(t, err)
	listed, err := cat.ListSignatureEvents(context.Background(), gen.ListSignatureEventsParams{SignatureID: sig.ID, PageLimit: 10})
	require.NoError(t, err)
	assert.Empty(t, listed)
	require.Len(t, cat.events, 1)
	assert.True(t, cat.events[0].DeletedAt.Valid)
}

func TestHoneypotStatus_TailerNullUntilRun(t *testing.T) {
	cat := NewMemCatalog()
	svc := New(Deps{Catalog: cat, Now: func() time.Time { return time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC) }})
	st, err := svc.HoneypotStatus()
	require.NoError(t, err)
	assert.Nil(t, st.Tailer)
}

func TestHoneypotStatus_AfterRunOnceFillsCursors(t *testing.T) {
	cat := NewMemCatalog()
	logDir := filepath.Join(t.TempDir(), "global-logger")
	writeJSONL(t, logDir, participating, sampleLine("/", sampleIP, sampleUA, sampleJA4))
	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	svc := New(Deps{
		Catalog:        cat,
		TailerLogDir:   logDir,
		TailerDocument: participatingDoc(),
		Now:            func() time.Time { return now },
	})
	_, err := svc.TailOnce(context.Background())
	require.NoError(t, err)
	st, err := svc.HoneypotStatus()
	require.NoError(t, err)
	require.NotNil(t, st.Tailer)
	require.NotNil(t, st.Tailer.LastRunAt)
	assert.Equal(t, now.UTC(), st.Tailer.LastRunAt.UTC())
	require.NotEmpty(t, st.Tailer.Cursors)
	assert.Equal(t, participating, st.Tailer.Cursors[0].Site)
	assert.Greater(t, st.Tailer.Cursors[0].Offset, int64(0))
	assert.False(t, st.Tailer.Cursors[0].UpdatedAt.IsZero())
}
