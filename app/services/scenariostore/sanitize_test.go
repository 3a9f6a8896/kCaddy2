package scenariostore_test

import (
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Unicode helpers built numerically so no raw BOM/zero-width byte sits in source.
var (
	bomStr      = string(rune(0xFEFF))
	zwspStr     = string(rune(0x200B))
	combAcute   = string(rune(0x0301)) // combining acute accent
	precompEAcc = string(rune(0x00E9)) // precomposed é
)

func TestSanitizeName(t *testing.T) {
	// Decomposed é → NFC, a zero-width space removed, surrounding space trimmed.
	assert.Equal(t, "caf"+precompEAcc, scenariostore.SanitizeName("  cafe"+combAcute+zwspStr+"  "))
}

func TestSanitizeSingleLine(t *testing.T) {
	out, err := scenariostore.SanitizeSingleLine("a\nb\tc", 10)
	require.NoError(t, err)
	assert.Equal(t, "abc", out, "single-line strips newlines and tabs")

	_, err = scenariostore.SanitizeSingleLine(strings.Repeat("a", 11), 10)
	assert.ErrorIs(t, err, scenariostore.ErrTooLong)
}

func TestSanitizeDocument(t *testing.T) {
	out, changed := scenariostore.SanitizeDocument(bomStr + "paths:\r\n  root: x\n")
	assert.True(t, changed)
	assert.NotContains(t, out, bomStr)
	assert.NotContains(t, out, "\r")
}

func TestSanitizeValues(t *testing.T) {
	sec, ok := caddyconfig.SectionByID("reverse_proxy")
	require.True(t, ok)

	v := map[string]any{
		"matcher":       "cafe" + combAcute + "\nX", // NFC + single-line newline strip
		"uri":           strings.Repeat("a", 3000),
		"custom_config": "line1\nline2", // multi-line keeps newlines
	}
	out, issues := scenariostore.SanitizeValues(sec, v)
	m, ok := out.(map[string]any)
	require.True(t, ok)

	assert.Equal(t, "caf"+precompEAcc+"X", m["matcher"], "NFC applied and newline stripped from a single-line field")
	assert.Equal(t, "line1\nline2", m["custom_config"], "multi-line custom_config keeps its newlines")

	tooLong := false
	for _, iss := range issues {
		if iss.Code == "value.too_long" && iss.Path == "uri" {
			tooLong = true
		}
	}
	assert.True(t, tooLong, "a 3000-character uri yields value.too_long")
	assert.Len(t, m["uri"], 3000, "over-length values are not truncated")
}
