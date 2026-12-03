//go:build duckdb

package globallogger_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeLine(t *testing.T, dir, name, line string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(line+"\n"), 0o640))
}

func TestList_DuckDBFixtureAndFilters(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ts := time.Date(2026, 8, 3, 15, 0, 0, 0, time.UTC).Format(time.RFC3339)
	audit := `{"transaction":{"client_ip":"10.0.0.1","timestamp":"` + ts + `","request":{"method":"GET","uri":"/hello?q=1","headers":{"User-Agent":["curl"],"Host":["a.example"]}},"response":{"status":200}}}`
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.jsonl"), []byte(audit+"\n{not-json\n"), 0o640))
	writeLine(t, dir, "beta.jsonl", audit)
	waf := `{"id":"01H","ts":"` + ts + `","site":"alpha","audit_offset":0,"rule_id":"942100","method":"GET","uri":"/hello","remote_ip":"10.0.0.1"}`
	writeLine(t, dir, "alpha.waf.jsonl", waf)

	svc := globallogger.New(globallogger.WithLogDir(dir), globallogger.WithSiteIndex(globallogger.SiteIndex{
		"alpha": "edge",
		"beta":  "core",
	}))

	cases := []struct {
		name        string
		params      globallogger.ListParams
		wantLen     int
		wantSite    string
		wantSkipped int32
	}{
		{name: "default audit", params: globallogger.ListParams{}, wantLen: 2, wantSkipped: 1},
		{name: "site filter", params: globallogger.ListParams{Site: "alpha"}, wantLen: 1, wantSite: "alpha", wantSkipped: 1},
		{name: "group filter", params: globallogger.ListParams{Group: "edge"}, wantLen: 1, wantSite: "alpha", wantSkipped: 1},
		{name: "q filter", params: globallogger.ListParams{Q: "hello"}, wantLen: 2, wantSkipped: 1},
		{name: "stream waf", params: globallogger.ListParams{Stream: globallogger.StreamWAF}, wantLen: 1, wantSite: "alpha"},
		{name: "stream all", params: globallogger.ListParams{Stream: globallogger.StreamAll}, wantLen: 3, wantSkipped: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := svc.List(t.Context(), tc.params)
			require.NoError(t, err)
			require.Len(t, res.Data, tc.wantLen)
			assert.Equal(t, tc.wantSkipped, res.SkippedCorrupt)
			if tc.wantSite != "" && len(res.Data) > 0 {
				require.NotNil(t, res.Data[0].Site)
				assert.Equal(t, tc.wantSite, *res.Data[0].Site)
			}
		})
	}
}

func TestList_MissingDirEmptyWarning(t *testing.T) {
	t.Parallel()
	svc := globallogger.New(globallogger.WithLogDir(filepath.Join(t.TempDir(), "missing")))
	res, err := svc.List(t.Context(), globallogger.ListParams{})
	require.NoError(t, err)
	assert.Empty(t, res.Data)
	require.NotNil(t, res.Warning)
	require.NotNil(t, res.SourceFiles)
	assert.False(t, res.SourceFiles.DirectoryExists)
	assert.EqualValues(t, 0, res.SourceFiles.Audit)
	assert.EqualValues(t, 0, res.SourceFiles.Waf)
}

func TestList_SourceFilesWholeDirCountIndependentOfFilters(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ts := time.Date(2026, 8, 3, 15, 0, 0, 0, time.UTC).Format(time.RFC3339)
	audit := `{"transaction":{"client_ip":"10.0.0.1","timestamp":"` + ts + `","request":{"method":"GET","uri":"/hello","headers":{"User-Agent":["curl"],"Host":["a.example"]}},"response":{"status":200}}}`
	writeLine(t, dir, "alpha.jsonl", audit)
	writeLine(t, dir, "beta.jsonl", audit)
	waf := `{"id":"01H","ts":"` + ts + `","site":"alpha","audit_offset":0,"rule_id":"942100","method":"GET","uri":"/hello","remote_ip":"10.0.0.1"}`
	writeLine(t, dir, "alpha.waf.jsonl", waf)

	svc := globallogger.New(globallogger.WithLogDir(dir))

	// Even a stream=waf page (1 row) reports the whole-directory audit=2/waf=1 —
	// source_files must never be scoped to the page's own filters/limit/offset.
	res, err := svc.List(t.Context(), globallogger.ListParams{Stream: globallogger.StreamWAF})
	require.NoError(t, err)
	require.Len(t, res.Data, 1)
	require.NotNil(t, res.SourceFiles)
	assert.True(t, res.SourceFiles.DirectoryExists)
	assert.EqualValues(t, 2, res.SourceFiles.Audit)
	assert.EqualValues(t, 1, res.SourceFiles.Waf)
	assert.EqualValues(t, 3, res.SourceFiles.Total)

	res2, err := svc.List(t.Context(), globallogger.ListParams{Limit: 1})
	require.NoError(t, err)
	require.NotNil(t, res2.SourceFiles)
	assert.EqualValues(t, 2, res2.SourceFiles.Audit)
	assert.EqualValues(t, 1, res2.SourceFiles.Waf)
}

func TestGet_ByID(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ts := time.Date(2026, 8, 3, 15, 0, 0, 0, time.UTC).Format(time.RFC3339)
	line := `{"transaction":{"client_ip":"10.0.0.1","timestamp":"` + ts + `","request":{"method":"GET","uri":"/x","headers":{"Authorization":["Bearer tok"],"Cookie":["a=b"]}},"response":{"status":404}}}`
	writeLine(t, dir, "alpha.jsonl", line)

	svc := globallogger.New(globallogger.WithLogDir(dir), globallogger.WithSiteIndex(globallogger.SiteIndex{"alpha": "edge"}))
	list, err := svc.List(t.Context(), globallogger.ListParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)

	detail, err := svc.Get(t.Context(), list.Data[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "GET", detail.Method)
	assert.Equal(t, "[REDACTED]", detail.Headers["Authorization"])
	assert.Equal(t, "[REDACTED]", detail.Headers["Cookie"])
	assert.False(t, detail.JA4Overridden, "absent provenance defaults false")
	assert.Nil(t, detail.JA4H)
	assert.Nil(t, detail.JA4OverrideHeader)
}

func TestGet_OverrideProvenanceAndJA4H(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ts := time.Date(2026, 8, 5, 15, 0, 0, 0, time.UTC).Format(time.RFC3339)
	line := `{"transaction":{"client_ip":"10.0.0.1","timestamp":"` + ts + `","variables":{"ja4_fingerprint":"LOCAL_TX"},"request":{"method":"GET","uri":"/ov","headers":{"Host":["a.example"],"Ja4":[""],"Ja4h":["ge11_http"],"X-KCaddy-Ja4-Overridden":["true"],"X-KCaddy-Ja4-Override-Header":["CloudFront-Viewer-JA4-Fingerprint"]}},"response":{"status":200}}}`
	writeLine(t, dir, "alpha.jsonl", line)

	svc := globallogger.New(globallogger.WithLogDir(dir))
	list, err := svc.List(t.Context(), globallogger.ListParams{})
	require.NoError(t, err)
	require.Len(t, list.Data, 1)
	// List omits override chrome fields (ListItem has no ja4h/overridden).
	assert.Nil(t, list.Data[0].JA4, "empty overridden ja4 stays null on list too")

	detail, err := svc.Get(t.Context(), list.Data[0].ID)
	require.NoError(t, err)
	assert.Nil(t, detail.JA4, "empty override must not resurrect TX")
	require.NotNil(t, detail.JA4H)
	assert.Equal(t, "ge11_http", *detail.JA4H)
	assert.True(t, detail.JA4Overridden)
	require.NotNil(t, detail.JA4OverrideHeader)
	assert.Equal(t, "CloudFront-Viewer-JA4-Fingerprint", *detail.JA4OverrideHeader)
	_, hasOverridden := detail.Headers["X-KCaddy-Ja4-Overridden"]
	_, hasOverrideHdr := detail.Headers["X-KCaddy-Ja4-Override-Header"]
	assert.False(t, hasOverridden)
	assert.False(t, hasOverrideHdr)
	_, hasJa4 := detail.Headers["Ja4"]
	assert.True(t, hasJa4, "Ja4 kept in headers dump")
	assert.Equal(t, "ge11_http", detail.Headers["Ja4h"])
}

func TestCount_StreamAllAndWAF(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ts := time.Date(2026, 8, 3, 15, 0, 0, 0, time.UTC).Format(time.RFC3339)
	audit := `{"transaction":{"client_ip":"10.0.0.1","timestamp":"` + ts + `","request":{"method":"GET","uri":"/hello?q=1","headers":{"User-Agent":["curl"],"Host":["a.example"]}},"response":{"status":200}}}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.jsonl"), []byte(audit+"\n{not-json\n"), 0o640))
	writeLine(t, dir, "beta.jsonl", audit)
	waf := `{"id":"01H","ts":"` + ts + `","site":"alpha","audit_offset":0,"rule_id":"942100","method":"GET","uri":"/hello","remote_ip":"10.0.0.1"}`
	writeLine(t, dir, "alpha.waf.jsonl", waf)

	svc := globallogger.New(globallogger.WithLogDir(dir))
	res, err := svc.Count(t.Context())
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.EqualValues(t, 3, res.RequestsTotal, "StreamAll ingest then COUNT(*)")
	assert.EqualValues(t, 1, res.WafHitsTotal, "COUNT of stream=waf rows")
}

func TestCount_MissingDirZeros(t *testing.T) {
	t.Parallel()
	svc := globallogger.New(globallogger.WithLogDir(filepath.Join(t.TempDir(), "missing")))
	res, err := svc.Count(t.Context())
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.EqualValues(t, 0, res.RequestsTotal)
	assert.EqualValues(t, 0, res.WafHitsTotal)
}

func TestDistinctFingerprints_MissingDirEmpty(t *testing.T) {
	t.Parallel()
	svc := globallogger.New(globallogger.WithLogDir(filepath.Join(t.TempDir(), "missing")))
	fps, err := svc.DistinctFingerprints(t.Context())
	require.NoError(t, err)
	assert.Empty(t, fps)
}

func TestRedactHeaders(t *testing.T) {
	t.Parallel()
	out := globallogger.RedactHeaders(map[string]string{
		"Authorization": "Bearer x",
		"Cookie":        "a=b",
		"X-Trace":       "1",
	})
	assert.Equal(t, "[REDACTED]", out["Authorization"])
	assert.Equal(t, "[REDACTED]", out["Cookie"])
	assert.Equal(t, "1", out["X-Trace"])
}
