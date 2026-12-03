package mgmtsignatures

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func goldenList(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "lists", name+".caddy"))
	require.NoError(t, err)
	return raw
}

func TestRenderList_IPGolden(t *testing.T) {
	t.Parallel()
	body, stats := RenderList(kindIP, []string{"203.0.113.0/24", "198.51.100.7", "999.1.1.1", "0.0.0.0/0", "::/0"})
	assert.Equal(t, string(goldenList(t, "ip")), string(body))
	assert.EqualValues(t, 2, stats.Count)
	assert.EqualValues(t, 1, stats.DroppedInvalid)
	assert.EqualValues(t, 2, stats.DroppedUnsafe)
	assert.EqualValues(t, 0, stats.Truncated)
	assert.Equal(t, int64(len(body)), stats.Bytes)
}

func TestRenderList_UAGoldenAndDrops(t *testing.T) {
	t.Parallel()
	body, stats := RenderList(kindUA, []string{
		`quote"inside`,
		`back\slash`,
		"HoneypotBadUA/1.0",
		"Bad{UA}",
		"line\nbreak",
		"*",
		"Mozilla*",
		"*zilla",
		"*ozil*",
	})
	assert.Equal(t, string(goldenList(t, "ua")), string(body))
	line := string(body)
	assert.True(t, strings.HasSuffix(line, "\n"))
	kept := strings.Split(strings.TrimSuffix(line, "\n"), "\n")
	require.Len(t, kept, 3)
	for _, l := range kept {
		assert.True(t, strings.HasPrefix(l, `header {args[0]} "`), l)
		assert.Equal(t, 1, strings.Count(l, `header {args[0]}`), l)
	}
	assert.NotContains(t, line, "Bad{UA}")
	assert.NotContains(t, line, `"*"`)
	assert.NotContains(t, line, "Mozilla*")
	assert.NotContains(t, line, "*zilla")
	assert.NotContains(t, line, "*ozil*")
	assert.EqualValues(t, 3, stats.Count)
	assert.EqualValues(t, 6, stats.DroppedUnsafe) // brace, newline, four wildcards
	assert.EqualValues(t, 0, stats.DroppedInvalid)
}

func TestRenderList_JA4Golden(t *testing.T) {
	t.Parallel()
	body, stats := RenderList(kindJA4, []string{"t13d1516h2_8daaf6152771_b0da82dd1658"})
	assert.Equal(t, string(goldenList(t, "ja4")), string(body))
	assert.EqualValues(t, 1, stats.Count)
}

func TestRenderList_EmptyGolden(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{kindIP, kindUA, kindJA4} {
		body, stats := RenderList(kind, nil)
		assert.Equal(t, string(goldenList(t, "empty")), string(body), kind)
		assert.EqualValues(t, 0, stats.Count)
	}
}

func TestCapEntries_DropsOldestHoneypotNotImportManual(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	entries := make([]Entry, 0, 5001)
	entries = append(entries, Entry{Kind: kindUA, Value: "honeypot-oldest", Origin: originHoneypot, LastSeenAt: base})
	for i := 0; i < 4999; i++ {
		entries = append(entries, Entry{
			Kind: kindUA, Value: "import-" + strconv.Itoa(i), Origin: originImport, LastSeenAt: base.Add(time.Duration(i+1) * time.Second),
		})
	}
	entries = append(entries, Entry{Kind: kindUA, Value: "manual-keep", Origin: originManual, LastSeenAt: base.Add(time.Hour)})
	kept, truncated := CapEntries(kindUA, entries)
	require.Len(t, kept, 5000)
	assert.EqualValues(t, 1, truncated)
	for _, e := range kept {
		assert.NotEqual(t, "honeypot-oldest", e.Value)
		assert.NotEqual(t, originHoneypot, e.Origin)
	}
	values := make([]string, 0, len(kept))
	for _, e := range kept {
		values = append(values, e.Value)
	}
	body, stats := RenderList(kindUA, values)
	assert.EqualValues(t, 5000, stats.Count)
	assert.EqualValues(t, 0, stats.Truncated)
	assert.NotContains(t, string(body), "honeypot-oldest")
	assert.Contains(t, string(body), "manual-keep")
}
