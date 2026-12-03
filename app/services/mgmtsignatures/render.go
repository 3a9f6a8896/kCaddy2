package mgmtsignatures

import (
	"net/netip"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
)

const (
	capIP         = 20000
	capUA         = 5000
	capJA4        = 5000
	maxListBytes  = 4 << 20
	maxUAValueLen = 1024
	emptyListLine = "expression false\n"
)

// KindStats is per-file render accounting for materialize/status.
type KindStats struct {
	Count          int32
	DroppedInvalid int32
	DroppedUnsafe  int32
	Truncated      int32
	Bytes          int64
}

func kindCap(kind string) int {
	switch kind {
	case kindUA, kindJA4:
		return capUA
	default:
		return capIP
	}
}

// CapEntries drops overflow by oldest last_seen_at among origin=honeypot, then
// ingest, never evicting import/manual first (R7).
func CapEntries(kind string, entries []Entry) ([]Entry, int32) {
	limit := kindCap(kind)
	if len(entries) <= limit {
		return append([]Entry{}, entries...), 0
	}
	remaining := append([]Entry{}, entries...)
	var truncated int32
	for len(remaining) > limit {
		idx := oldestIndex(remaining, originHoneypot)
		if idx < 0 {
			idx = oldestIndex(remaining, originIngest)
		}
		if idx < 0 {
			idx = oldestIndexAny(remaining)
		}
		remaining = append(remaining[:idx], remaining[idx+1:]...)
		truncated++
	}
	return remaining, truncated
}

func oldestIndex(entries []Entry, origin string) int {
	best := -1
	for i, e := range entries {
		if e.Origin != origin {
			continue
		}
		if best < 0 || e.LastSeenAt.Before(entries[best].LastSeenAt) {
			best = i
		}
	}
	return best
}

func oldestIndexAny(entries []Entry) int {
	best := 0
	for i := 1; i < len(entries); i++ {
		if entries[i].LastSeenAt.Before(entries[best].LastSeenAt) {
			best = i
		}
	}
	return best
}

// RenderList writes matcher lines + trailing newline (empty → expression false).
// kind=ua emits one `header {args[0]} "v"` line per value so Caddy 2.11.4
// can OR same-field matchers; other kinds keep a single space-separated line.
func RenderList(kind string, values []string) ([]byte, KindStats) {
	var stats KindStats
	kept := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, raw := range values {
		v, drop, unsafe := normalizeListValue(kind, raw)
		if drop {
			if unsafe {
				stats.DroppedUnsafe++
			} else {
				stats.DroppedInvalid++
			}
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		kept = append(kept, v)
	}
	sort.Strings(kept)
	limit := kindCap(kind)
	if len(kept) > limit {
		stats.Truncated = int32(len(kept) - limit)
		kept = kept[:limit]
	}
	body := renderLine(kind, kept)
	if int64(len(body)) > maxListBytes {
		// Drop from the end until under the byte cap.
		for len(kept) > 0 && int64(len(renderLine(kind, kept))) > maxListBytes {
			kept = kept[:len(kept)-1]
			stats.Truncated++
		}
		body = renderLine(kind, kept)
	}
	stats.Count = int32(len(kept))
	stats.Bytes = int64(len(body))
	return body, stats
}

func renderLine(kind string, values []string) []byte {
	if len(values) == 0 {
		return []byte(emptyListLine)
	}
	var b strings.Builder
	switch kind {
	case kindUA:
		for i, v := range values {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(`header {args[0]} "`)
			b.WriteString(escapeUA(v))
			b.WriteByte('"')
		}
	case kindJA4:
		b.WriteString("vars {http.vars.ja4}")
		for _, v := range values {
			b.WriteByte(' ')
			b.WriteString(v)
		}
	default:
		b.WriteString("{args[0]}")
		for _, v := range values {
			b.WriteByte(' ')
			b.WriteString(v)
		}
	}
	b.WriteByte('\n')
	return []byte(b.String())
}

func escapeUA(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	return v
}

func normalizeListValue(kind, raw string) (value string, drop, unsafe bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true, false
	}
	switch kind {
	case kindIP:
		return normalizeIP(raw)
	case kindUA:
		if uaUnsafe(raw) {
			return "", true, true
		}
		return raw, false, false
	case kindJA4:
		if !globallogger.ValidJA4(raw) {
			return "", true, false
		}
		return raw, false, false
	default:
		return "", true, false
	}
}

func normalizeIP(raw string) (string, bool, bool) {
	if pfx, err := netip.ParsePrefix(raw); err == nil {
		if pfx.Bits() == 0 {
			return "", true, true
		}
		return pfx.Masked().String(), false, false
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		return addr.String(), false, false
	}
	return "", true, false
}

func uaUnsafe(v string) bool {
	if len(v) > maxUAValueLen {
		return true
	}
	if v == "*" || strings.HasPrefix(v, "*") || strings.HasSuffix(v, "*") {
		return true
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7F || r == '{' || r == '}' {
			return true
		}
		if r == utf8.RuneError {
			return true
		}
	}
	return false
}
