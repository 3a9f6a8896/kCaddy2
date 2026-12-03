package globallogger

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHitsFromParsed_A023EmptyOverrideSkipped(t *testing.T) {
	t.Parallel()
	raw := map[string]any{
		"transaction": map[string]any{
			"timestamp": "2026-08-05T12:00:00Z",
			"client_ip": "10.0.0.1",
			"variables": map[string]any{
				"ja4_fingerprint": "t13d1516h2_8daaf6152771_b18636ce12ae",
				"ja4":             "t13d1516h2_8daaf6152771_b18636ce12ae",
			},
			"request": map[string]any{
				"method": "GET",
				"uri":    "/x",
				"headers": map[string]any{
					"Host":                         []any{"example.com"},
					"User-Agent":                   []any{"curl/8.0"},
					"Ja4":                          []any{""},
					"X-KCaddy-Ja4-Overridden":      []any{"true"},
					"X-KCaddy-Ja4-Override-Header": []any{"CloudFront-Viewer-JA4-Fingerprint"},
					"Ja4h":                         []any{"ge11nn010000_aaaaaaaaaaaa_bbbbbbbbbbbb"},
				},
			},
			"response": map[string]any{"status": 200},
		},
	}
	b, err := json.Marshal(raw)
	require.NoError(t, err)
	row, err := parseLine(StreamAudit, b)
	require.NoError(t, err)
	assert.Equal(t, "", row.JA4)

	hits := HitsFromParsed("example.com", row.RemoteIP, row.UserAgent, row.JA4, row.Ts, row.JA4Overridden, row.JA4OverrideHeader)
	kinds := hitKinds(hits)
	assert.Contains(t, kinds, KindIP)
	assert.Contains(t, kinds, KindUA)
	assert.NotContains(t, kinds, KindJA4, "empty override JA4 must not become a catalog hit")
	assert.NotContains(t, kinds, "ja4h")
}

func TestHitsFromParsed_InvalidJA4Skipped(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	hits := HitsFromParsed("site", "1.1.1.1", "Mozilla", "t13d_LOCAL_FROM_TX", ts, false, "")
	kinds := hitKinds(hits)
	assert.Contains(t, kinds, KindIP)
	assert.Contains(t, kinds, KindUA)
	assert.NotContains(t, kinds, KindJA4)

	hits = HitsFromParsed("site", "", "", "ge11nn010000_aaaaaaaaaaaa_bbbbbbbbbbbb", ts, false, "")
	assert.Empty(t, hits, "JA4H-shaped value must not be stored as ja4")
}

func TestHitsFromParsed_ValidJA4Kept(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	const ja4 = "t13d1516h2_8daaf6152771_b18636ce12ae"
	hits := HitsFromParsed("edge", "10.0.0.2", "curl", ja4, ts, true, "CF-JA4")
	fps := CollectDistinctFingerprints(hits)
	require.Len(t, fps, 3)
	var got *Fingerprint
	for i := range fps {
		if fps[i].Kind == KindJA4 {
			got = &fps[i]
		}
	}
	require.NotNil(t, got)
	assert.Equal(t, ja4, got.Value)
	assert.Equal(t, "edge", got.LastSeenSite)
	assert.True(t, got.JA4Overridden)
	assert.Equal(t, "CF-JA4", got.JA4OverrideHeader)
}

func TestCollectDistinctFingerprints_LastSeenWins(t *testing.T) {
	t.Parallel()
	t1 := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	hits := []FingerprintHit{
		{Kind: KindIP, Value: "10.0.0.1", SeenAt: t1, Site: "a"},
		{Kind: KindIP, Value: "10.0.0.1", SeenAt: t2, Site: "b"},
	}
	fps := CollectDistinctFingerprints(hits)
	require.Len(t, fps, 1)
	assert.Equal(t, t1, fps[0].FirstSeenAt)
	assert.Equal(t, t2, fps[0].LastSeenAt)
	assert.Equal(t, "b", fps[0].LastSeenSite)
}

func TestHitsFromParsed_SkipsEmptyValues(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	hits := HitsFromParsed("site", "  ", "", "", ts, false, "")
	assert.Empty(t, hits)
}

func hitKinds(hits []FingerprintHit) []string {
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Kind)
	}
	return out
}
