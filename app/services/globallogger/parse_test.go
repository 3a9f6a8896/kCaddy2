package globallogger

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAudit_OverrideAwareEmptyJA4SkipsTX(t *testing.T) {
	t.Parallel()
	raw := map[string]any{
		"transaction": map[string]any{
			"timestamp": "2026-08-05T12:00:00Z",
			"client_ip": "10.0.0.1",
			"variables": map[string]any{
				"ja4_fingerprint": "t13d_LOCAL_FROM_TX",
				"ja4":             "t13d_LOCAL_FROM_TX",
			},
			"request": map[string]any{
				"method": "GET",
				"uri":    "/x",
				"headers": map[string]any{
					"Host":                              []any{"example.com"},
					"Ja4":                               []any{""},
					"X-KCaddy-Ja4-Overridden":           []any{"true"},
					"X-KCaddy-Ja4-Override-Header":      []any{"CloudFront-Viewer-JA4-Fingerprint"},
					"CloudFront-Viewer-JA4-Fingerprint": []any{"t13d1516h2_combo0001_e5627efa2ab5"},
					"Ja4h":                              []any{"ge11_http_sample"},
				},
			},
			"response": map[string]any{"status": 200},
		},
	}
	b, err := json.Marshal(raw)
	require.NoError(t, err)

	row, err := parseLine(StreamAudit, b)
	require.NoError(t, err)
	assert.True(t, row.JA4Overridden)
	assert.Equal(t, "t13d1516h2_combo0001_e5627efa2ab5", row.JA4, "override header value when Ja4 empty")
	assert.Equal(t, "CloudFront-Viewer-JA4-Fingerprint", row.JA4OverrideHeader)
	assert.Equal(t, "ge11_http_sample", row.JA4H)
	_, hasOverridden := row.Headers["X-KCaddy-Ja4-Overridden"]
	_, hasOverrideHdr := row.Headers["X-KCaddy-Ja4-Override-Header"]
	assert.False(t, hasOverridden, "synthetic overridden stripped from headers dump")
	assert.False(t, hasOverrideHdr, "synthetic override-header stripped from headers dump")
	assert.Equal(t, "", row.Headers["Ja4"], "Ja4 kept in dump even when empty")
	assert.Equal(t, "ge11_http_sample", row.Headers["Ja4h"], "Ja4h kept in dump")
}

func TestParseAudit_OverrideEmptyJa4SkipsTXWithoutUpstreamHeader(t *testing.T) {
	t.Parallel()
	raw := map[string]any{
		"transaction": map[string]any{
			"timestamp": "2026-08-05T12:00:00Z",
			"variables": map[string]any{"ja4_fingerprint": "t13d_LOCAL_FROM_TX"},
			"request": map[string]any{
				"method": "GET",
				"uri":    "/x",
				"headers": map[string]any{
					"Ja4":                          []any{""},
					"X-KCaddy-Ja4-Overridden":      []any{"true"},
					"X-KCaddy-Ja4-Override-Header": []any{"X-Edge-Ja4"},
				},
			},
		},
	}
	b, err := json.Marshal(raw)
	require.NoError(t, err)
	row, err := parseLine(StreamAudit, b)
	require.NoError(t, err)
	assert.True(t, row.JA4Overridden)
	assert.Equal(t, "", row.JA4, "no upstream header value and empty Ja4 must not use TX")
}

func TestParseAudit_OverrideTruthyVariants(t *testing.T) {
	t.Parallel()
	for _, truthy := range []string{"true", "TRUE", "1", "True"} {
		t.Run(truthy, func(t *testing.T) {
			raw := `{"transaction":{"timestamp":"2026-08-05T12:00:00Z","request":{"method":"GET","uri":"/","headers":{"Ja4":["upstream-ja4"],"X-KCaddy-Ja4-Overridden":["` + truthy + `"],"X-KCaddy-Ja4-Override-Header":["CF-JA4"]}}}}`
			row, err := parseLine(StreamAudit, []byte(raw))
			require.NoError(t, err)
			assert.True(t, row.JA4Overridden)
			assert.Equal(t, "upstream-ja4", row.JA4)
			assert.Equal(t, "CF-JA4", row.JA4OverrideHeader)
		})
	}
}

func TestParseAudit_NoOverrideKeepsTXFallback(t *testing.T) {
	t.Parallel()
	raw := `{"transaction":{"timestamp":"2026-08-05T12:00:00Z","variables":{"ja4_fingerprint":"from-tx"},"request":{"method":"GET","uri":"/","headers":{"Host":["h"]}}}}`
	row, err := parseLine(StreamAudit, []byte(raw))
	require.NoError(t, err)
	assert.False(t, row.JA4Overridden)
	assert.Equal(t, "from-tx", row.JA4)
	assert.Equal(t, "", row.JA4OverrideHeader)
	assert.Equal(t, "", row.JA4H)
}

func TestParseAudit_JA4HFromTX(t *testing.T) {
	t.Parallel()
	raw := `{"transaction":{"timestamp":"2026-08-05T12:00:00Z","variables":{"ja4h_fingerprint":"tx-ja4h"},"request":{"method":"GET","uri":"/","headers":{"Host":["h"]}}}}`
	row, err := parseLine(StreamAudit, []byte(raw))
	require.NoError(t, err)
	assert.Equal(t, "tx-ja4h", row.JA4H)
}

func TestParseAudit_StripSyntheticsCaseInsensitive(t *testing.T) {
	t.Parallel()
	raw := `{"transaction":{"timestamp":"2026-08-05T12:00:00Z","request":{"method":"GET","uri":"/","headers":{"x-kcaddy-ja4-overridden":["true"],"x-kcaddy-ja4-override-header":["Up"],"Ja4":["v"]}}}}`
	row, err := parseLine(StreamAudit, []byte(raw))
	require.NoError(t, err)
	assert.True(t, row.JA4Overridden)
	assert.NotContains(t, row.Headers, "x-kcaddy-ja4-overridden")
	assert.NotContains(t, row.Headers, "x-kcaddy-ja4-override-header")
	assert.Equal(t, "v", row.JA4)
}

func TestParseWafHit_ProvenanceFields(t *testing.T) {
	t.Parallel()
	raw := `{"id":"01H","ts":"2026-08-05T12:00:00Z","site":"a","audit_offset":0,"rule_id":"942100","ja4":"","ja4h":"h1","ja4_overridden":true,"ja4_override_header":"CF-JA4","method":"GET","uri":"/"}`
	row, err := parseLine(StreamWAF, []byte(raw))
	require.NoError(t, err)
	assert.Equal(t, "", row.JA4)
	assert.Equal(t, "h1", row.JA4H)
	assert.True(t, row.JA4Overridden)
	assert.Equal(t, "CF-JA4", row.JA4OverrideHeader)
}

func TestParseAuditLine_SampleShape(t *testing.T) {
	t.Parallel()
	raw := `{"transaction":{"timestamp":"2026-08-03T12:00:00Z","client_ip":"203.0.113.9","unique_id":"tx-1","request":{"method":"GET","uri":"/admin?x=1","headers":{"User-Agent":["curl/8"],"Host":["example.com"],"Ja4":["t13d1516h2_8daaf6152771_b0da82dd1658"]}},"response":{"http_status":200}}}`
	row, err := ParseAuditLine([]byte(raw))
	require.NoError(t, err)
	assert.Equal(t, "/admin", row.Path)
	assert.Equal(t, "x=1", row.Querystring)
	assert.Equal(t, "203.0.113.9", row.ClientIP)
	assert.Equal(t, "curl/8", row.UserAgent)
	assert.Equal(t, "t13d1516h2_8daaf6152771_b0da82dd1658", row.JA4)
	assert.Equal(t, "curl/8", row.Header("User-Agent"))
}
