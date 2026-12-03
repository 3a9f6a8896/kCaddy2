package globallogger_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/stretchr/testify/require"
)

const sampleAuditHit = `{"transaction":{"timestamp":"2026-08-03T12:00:00Z","client_ip":"203.0.113.9","unique_id":"tx-1","request":{"method":"GET","uri":"/admin?x=1","headers":{"User-Agent":["curl/8"],"Host":["example.com"],"Ja4":["t13d"]}},"response":{"http_status":403},"interrupted":false},"messages":[{"message":"XSS Attack Detected","details":{"ruleId":"941100","severity":"2","tags":["OWASP_CRS","attack-xss"],"phase":2}}]}`

const sampleAuditClean = `{"transaction":{"timestamp":"2026-08-03T12:00:01Z","client_ip":"203.0.113.10","unique_id":"tx-2","request":{"method":"GET","uri":"/","headers":{"Host":["example.com"]}},"response":{"http_status":200}},"messages":[]}`

func TestDeriveOnce_AppendsHitFromAudit(t *testing.T) {
	dir := t.TempDir()
	cursorDir := filepath.Join(dir, "cursors")
	logDir := filepath.Join(dir, "global-logger")
	require.NoError(t, os.MkdirAll(logDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "example.com.jsonl"), []byte(sampleAuditHit+"\n"), 0o644))

	stats, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 1, stats.HitsAppended)
	require.Equal(t, 0, stats.SkippedCorrupt)

	raw, err := os.ReadFile(filepath.Join(logDir, "example.com.waf.jsonl"))
	require.NoError(t, err)
	var hit globallogger.WafHit
	require.NoError(t, json.Unmarshal(bytesTrimLine(raw), &hit))
	require.Equal(t, "941100", hit.RuleID)
	require.Equal(t, "example.com", hit.Site)
	require.Equal(t, "GET", hit.Method)
	require.Equal(t, "203.0.113.9", hit.RemoteIP)
	require.Equal(t, "tx-1", hit.UniqueID)
	require.Equal(t, int64(0), hit.AuditOffset)
	require.NotEmpty(t, hit.ID)
	require.Contains(t, hit.URI, "/admin")
}

func TestDeriveOnce_CursorResumeIdempotent(t *testing.T) {
	dir := t.TempDir()
	cursorDir := filepath.Join(dir, "cursors")
	logDir := filepath.Join(dir, "global-logger")
	require.NoError(t, os.MkdirAll(logDir, 0o750))
	audit := filepath.Join(logDir, "example.com.jsonl")
	require.NoError(t, os.WriteFile(audit, []byte(sampleAuditHit+"\n"), 0o644))

	stats1, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 1, stats1.HitsAppended)

	stats2, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 0, stats2.HitsAppended)

	// Append another hit line; cursor should resume.
	f, err := os.OpenFile(audit, os.O_APPEND|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	_, err = f.WriteString(sampleAuditHit + "\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	stats3, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 1, stats3.HitsAppended)

	raw, err := os.ReadFile(filepath.Join(logDir, "example.com.waf.jsonl"))
	require.NoError(t, err)
	lines := nonEmptyLines(string(raw))
	require.Len(t, lines, 2)
}

func TestDeriveOnce_SkipsCorruptAndPartialLine(t *testing.T) {
	dir := t.TempDir()
	cursorDir := filepath.Join(dir, "cursors")
	logDir := filepath.Join(dir, "global-logger")
	require.NoError(t, os.MkdirAll(logDir, 0o750))
	content := sampleAuditHit + "\n" + "{not-json\n" + sampleAuditClean + "\n" + `{"transaction":{"unique_id":"partial"`
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "site.jsonl"), []byte(content), 0o644))

	stats, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 1, stats.HitsAppended)
	require.GreaterOrEqual(t, stats.SkippedCorrupt, 1)

	// Complete the partial line with a hit — next pass should pick it up.
	f, err := os.OpenFile(filepath.Join(logDir, "site.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	_, err = f.WriteString(`,"timestamp":"2026-08-03T12:00:02Z","client_ip":"1.1.1.1","request":{"method":"POST","uri":"/x"}},"messages":[{"details":{"ruleId":"920100","phase":1}}]}` + "\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	stats2, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 1, stats2.HitsAppended)
}

func TestDeriveOnce_CleanAuditDoesNotCreateWaf(t *testing.T) {
	dir := t.TempDir()
	cursorDir := filepath.Join(dir, "cursors")
	logDir := filepath.Join(dir, "global-logger")
	require.NoError(t, os.MkdirAll(logDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(logDir, "clean.jsonl"), []byte(sampleAuditClean+"\n"), 0o644))

	stats, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 0, stats.HitsAppended)
	_, err = os.Stat(filepath.Join(logDir, "clean.waf.jsonl"))
	require.True(t, os.IsNotExist(err))
}

func TestDeriveOnce_TruncateResetsCursor(t *testing.T) {
	dir := t.TempDir()
	cursorDir := filepath.Join(dir, "cursors")
	logDir := filepath.Join(dir, "global-logger")
	require.NoError(t, os.MkdirAll(logDir, 0o750))
	audit := filepath.Join(logDir, "rot.jsonl")
	require.NoError(t, os.WriteFile(audit, []byte(sampleAuditHit+"\n"+sampleAuditHit+"\n"), 0o644))

	stats1, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 2, stats1.HitsAppended)

	// Simulate copytruncate: shrink file, rewrite one hit.
	require.NoError(t, os.WriteFile(audit, []byte(sampleAuditHit+"\n"), 0o644))
	stats2, err := globallogger.DeriveOnce(globallogger.DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
	require.NoError(t, err)
	require.Equal(t, 1, stats2.HitsAppended)
}

func TestSweepOnce_DeletesAgedKeepsFresh(t *testing.T) {
	dir := t.TempDir()
	logDir := filepath.Join(dir, "global-logger")
	require.NoError(t, os.MkdirAll(logDir, 0o750))

	fresh := filepath.Join(logDir, "fresh.jsonl")
	aged := filepath.Join(logDir, "aged.jsonl")
	rotated := filepath.Join(logDir, "aged.jsonl.1")
	require.NoError(t, os.WriteFile(fresh, []byte("{}\n"), 0o644))
	require.NoError(t, os.WriteFile(aged, []byte("{}\n"), 0o644))
	require.NoError(t, os.WriteFile(rotated, []byte("{}\n"), 0o644))

	now := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	old := now.Add(-20 * 24 * time.Hour)
	require.NoError(t, os.Chtimes(aged, old, old))
	require.NoError(t, os.Chtimes(rotated, old, old))
	require.NoError(t, os.Chtimes(fresh, now, now))

	stats, err := globallogger.SweepOnce(globallogger.SweepOptions{
		LogDir:     logDir,
		RetainDays: 14,
		Now:        now,
	})
	require.NoError(t, err)
	require.Equal(t, 2, stats.Removed)
	require.Equal(t, 1, stats.Kept)

	_, err = os.Stat(fresh)
	require.NoError(t, err)
	_, err = os.Stat(aged)
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(rotated)
	require.True(t, os.IsNotExist(err))
}

func bytesTrimLine(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}
