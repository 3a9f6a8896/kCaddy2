package mgmtsignatures

import (
	"testing"
	"time"

	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeBlockSet(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)

	row := func(kind, value, verdict, origin string, black, white bool) gen.ListBlockSetCandidatesRow {
		return gen.ListBlockSetCandidatesRow{
			Kind: kind, Value: value, Verdict: verdict, Origin: origin,
			LastSeenAt: ts, OnBlacklist: black, OnWhitelist: white,
		}
	}

	has := func(entries []Entry, value string) bool {
		for _, e := range entries {
			if e.Value == value {
				return true
			}
		}
		return false
	}

	tests := []struct {
		name   string
		rows   []gen.ListBlockSetCandidatesRow
		wantIP []string
		wantUA []string
		wantJA []string
	}{
		{
			name:   "bad IP in",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "198.51.100.7", "bad", "ingest", false, false)},
			wantIP: []string{"198.51.100.7"},
		},
		{
			name:   "honeypot-origin IP in",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "203.0.113.9", "bad", "honeypot", false, false)},
			wantIP: []string{"203.0.113.9"},
		},
		{
			name:   "honeypot-origin UA out",
			rows:   []gen.ListBlockSetCandidatesRow{row("ua", "BadBot/1.0", "bad", "honeypot", false, false)},
			wantUA: nil,
		},
		{
			name:   "honeypot-origin UA in once blacklisted",
			rows:   []gen.ListBlockSetCandidatesRow{row("ua", "BadBot/1.0", "bad", "honeypot", true, false)},
			wantUA: []string{"BadBot/1.0"},
		},
		{
			name:   "import-origin bad UA in",
			rows:   []gen.ListBlockSetCandidatesRow{row("ua", "ImportBad/1", "bad", "import", false, false)},
			wantUA: []string{"ImportBad/1"},
		},
		{
			name:   "blacklist-membership good row in",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "198.51.100.8", "good", "ingest", true, false)},
			wantIP: []string{"198.51.100.8"},
		},
		{
			name:   "whitelist good row out",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "198.51.100.9", "good", "ingest", false, true)},
			wantIP: nil,
		},
		{
			name:   "bad + whitelist out",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "198.51.100.10", "bad", "ingest", false, true)},
			wantIP: nil,
		},
		{
			name:   "both roles out (whitelist wins)",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "198.51.100.11", "bad", "ingest", true, true)},
			wantIP: nil,
		},
		{
			name:   "manual good out",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "198.51.100.12", "good", "manual", false, false)},
			wantIP: nil,
		},
		{
			name:   "manual bad in",
			rows:   []gen.ListBlockSetCandidatesRow{row("ip", "198.51.100.13", "bad", "manual", false, false)},
			wantIP: []string{"198.51.100.13"},
		},
		{
			name:   "import bad in",
			rows:   []gen.ListBlockSetCandidatesRow{row("ja4", "t13d1516h2_8daaf6152771_b0da82dd1658", "bad", "import", false, false)},
			wantJA: []string{"t13d1516h2_8daaf6152771_b0da82dd1658"},
		},
		{
			name: "per kind partition",
			rows: []gen.ListBlockSetCandidatesRow{
				row("ip", "198.51.100.7", "bad", "ingest", false, false),
				row("ua", "ImportBad/1", "bad", "import", false, false),
				row("ja4", "t13d1516h2_8daaf6152771_b0da82dd1658", "bad", "manual", false, false),
			},
			wantIP: []string{"198.51.100.7"},
			wantUA: []string{"ImportBad/1"},
			wantJA: []string{"t13d1516h2_8daaf6152771_b0da82dd1658"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeBlockSet(tc.rows)
			if len(tc.wantIP) == 0 {
				assert.Empty(t, got.IP)
			} else {
				for _, v := range tc.wantIP {
					assert.True(t, has(got.IP, v), "ip %s", v)
				}
			}
			if len(tc.wantUA) == 0 {
				assert.Empty(t, got.UA)
			} else {
				for _, v := range tc.wantUA {
					assert.True(t, has(got.UA, v), "ua %s", v)
				}
			}
			if len(tc.wantJA) == 0 {
				assert.Empty(t, got.JA4)
			} else {
				for _, v := range tc.wantJA {
					assert.True(t, has(got.JA4, v), "ja4 %s", v)
				}
			}
			if tc.name == "per kind partition" {
				require.Len(t, got.IP, 1)
				require.Len(t, got.UA, 1)
				require.Len(t, got.JA4, 1)
			}
		})
	}
}

func TestComputeBlockSet_DoesNotWriteVerdict(t *testing.T) {
	t.Parallel()
	rows := []gen.ListBlockSetCandidatesRow{{
		Kind: "ip", Value: "198.51.100.7", Verdict: "good", Origin: "ingest",
		OnBlacklist: true,
	}}
	_ = ComputeBlockSet(rows)
	assert.Equal(t, "good", rows[0].Verdict)
}
