package caddycompile

import (
	"strings"
	"unicode"
)

// escapeQuoted escapes s for use inside a Caddyfile double-quoted string
// (backslash, quote, and control chars). Does not add surrounding quotes.
func escapeQuoted(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteRune(' ')
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sanitizeHostToken allows Caddy host patterns (letters, digits, . _ - *).
// Other runes become '_' so injection cannot close blocks or inject directives.
func sanitizeHostToken(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "default"
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '.' || r == '_' || r == '-' || r == '*':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "default"
	}
	return out
}

// sanitizeHeaderName allows token characters for header names in directive position.
func sanitizeHeaderName(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// parseHeaderKV splits "Name: value" (first ": "). Empty name → ok=false.
func parseHeaderKV(item string) (name, value string, ok bool) {
	name, value, found := strings.Cut(item, ": ")
	name = strings.TrimSpace(name)
	if !found || name == "" {
		return "", "", false
	}
	return name, strings.TrimSpace(value), true
}
