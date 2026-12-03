package scenariostore

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"golang.org/x/text/unicode/norm"
)

// ErrTooLong is returned by SanitizeSingleLine when the sanitised value is
// longer than maxLen runes.
var ErrTooLong = errors.New("scenariostore: value too long")

// Default single-line and multi-line caps when a catalogue field sets no MaxLen.
const (
	defaultSingleLineMax = 512
	defaultMultiLineMax  = 8192
)

// SanitizeDocument sanitises whole scenario content: caddyconfig.Sanitize (strip
// BOM, CRLF→LF, control and zero-width characters) then NFC normalisation.
func SanitizeDocument(content string) (out string, changed bool) {
	b, ch := caddyconfig.Sanitize([]byte(content))
	n := norm.NFC.String(string(b))
	if n != string(b) {
		ch = true
	}
	return n, ch
}

// SanitizeName NFC-normalises, strips control and zero-width characters, and
// trims surrounding white space. It does not enforce the name grammar.
func SanitizeName(s string) string {
	return strings.TrimSpace(norm.NFC.String(stripControl(s, false)))
}

// SanitizeSingleLine sanitises a single-line value: like SanitizeName it also
// strips \r \n \t. It never truncates; a value longer than maxLen runes is
// returned unchanged with ErrTooLong. maxLen <= 0 disables the length check.
func SanitizeSingleLine(s string, maxLen int) (string, error) {
	out := SanitizeName(s)
	if maxLen > 0 && utf8.RuneCountInString(out) > maxLen {
		return out, ErrTooLong
	}
	return out, nil
}

// sanitizeMultiLine keeps newlines and tabs: caddyconfig.Sanitize then NFC.
func sanitizeMultiLine(s string) string {
	b, _ := caddyconfig.Sanitize([]byte(s))
	return norm.NFC.String(string(b))
}

// stripControl drops the UTF-8 BOM, zero-width characters and C0/C1 control
// characters. When keepTabNL is true, tab and line feed survive and CR is
// dropped; otherwise CR, LF and tab are dropped too.
func stripControl(s string, keepTabNL bool) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == 0xFEFF:
			continue
		case r >= 0x200B && r <= 0x200D, r == 0x2060:
			continue
		case keepTabNL && (r == '\n' || r == '\t'):
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SanitizeValues walks component values by the catalogue of sec: single-line
// string fields use the field's MaxLen (default 512; names 64, uri 2048),
// multi-line text fields keep newlines and tabs (default cap 8192), keys unknown
// to the catalogue pass through untouched. Over-length values are not truncated;
// they produce an error issue value.too_long at the field path.
func SanitizeValues(sec caddyconfig.Section, v any) (any, []caddyconfig.Issue) {
	var issues []caddyconfig.Issue
	out := sanitizeObject(sec.Fields, v, "", &issues)
	return out, issues
}

// sanitizeObject sanitises the known keys of an object value against fields.
func sanitizeObject(fields []caddyconfig.Field, v any, path string, issues *[]caddyconfig.Issue) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	byKey := make(map[string]caddyconfig.Field, len(fields))
	for _, f := range fields {
		byKey[f.Key] = f
	}
	for k, val := range m {
		f, known := byKey[k]
		if !known {
			continue // keys unknown to the catalogue pass through untouched
		}
		m[k] = sanitizeField(f, val, joinPath(path, k), issues)
	}
	return m
}

// sanitizeField sanitises one value against its catalogue field.
func sanitizeField(f caddyconfig.Field, v any, path string, issues *[]caddyconfig.Issue) any {
	switch f.Type {
	case caddyconfig.FieldString, caddyconfig.FieldEnum, caddyconfig.FieldRef:
		return sanitizeScalarString(v, singleLineMax(f), path, issues)
	case caddyconfig.FieldText:
		return sanitizeTextString(v, textMax(f), path, issues)
	case caddyconfig.FieldStringList, caddyconfig.FieldRefList:
		arr, ok := v.([]any)
		if !ok {
			return v
		}
		for i := range arr {
			arr[i] = sanitizeScalarString(arr[i], singleLineMax(f), itemPath(path, i), issues)
		}
		return arr
	case caddyconfig.FieldObject:
		return sanitizeObject(f.Fields, v, path, issues)
	case caddyconfig.FieldObjectList, caddyconfig.FieldClauses:
		arr, ok := v.([]any)
		if !ok {
			return v
		}
		for i := range arr {
			arr[i] = sanitizeObject(f.Fields, arr[i], itemPath(path, i), issues)
		}
		return arr
	case caddyconfig.FieldOneOf:
		return sanitizeOneOf(f, v, path, issues)
	default:
		return v
	}
}

// sanitizeOneOf sanitises a one_of value by the shape of the concrete value.
func sanitizeOneOf(f caddyconfig.Field, v any, path string, issues *[]caddyconfig.Issue) any {
	switch val := v.(type) {
	case map[string]any:
		for _, variant := range f.Variants {
			if len(variant.Fields) > 0 {
				return sanitizeObject(variant.Fields, val, path, issues)
			}
		}
		return val
	case []any:
		for _, variant := range f.Variants {
			if len(variant.Fields) > 0 {
				for i := range val {
					val[i] = sanitizeObject(variant.Fields, val[i], itemPath(path, i), issues)
				}
				return val
			}
		}
		for i := range val {
			val[i] = sanitizeScalarString(val[i], defaultSingleLineMax, itemPath(path, i), issues)
		}
		return val
	case string:
		return sanitizeScalarString(val, defaultSingleLineMax, path, issues)
	default:
		return v
	}
}

func sanitizeScalarString(v any, maxLen int, path string, issues *[]caddyconfig.Issue) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	out, err := SanitizeSingleLine(s, maxLen)
	if errors.Is(err, ErrTooLong) {
		*issues = append(*issues, tooLongIssue(path, out, maxLen))
	}
	return out
}

func sanitizeTextString(v any, maxLen int, path string, issues *[]caddyconfig.Issue) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	out := sanitizeMultiLine(s)
	if maxLen > 0 && utf8.RuneCountInString(out) > maxLen {
		*issues = append(*issues, tooLongIssue(path, out, maxLen))
	}
	return out
}

func tooLongIssue(path, value string, maxLen int) caddyconfig.Issue {
	return caddyconfig.Issue{
		Path:         path,
		Code:         "value.too_long",
		Severity:     caddyconfig.SeverityError,
		Message:      "value is longer than the maximum length",
		Received:     value,
		ReceivedKind: "string",
	}
}

func singleLineMax(f caddyconfig.Field) int {
	if f.MaxLen > 0 {
		return f.MaxLen
	}
	return defaultSingleLineMax
}

func textMax(f caddyconfig.Field) int {
	if f.MaxLen > 0 {
		return f.MaxLen
	}
	return defaultMultiLineMax
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func itemPath(prefix string, i int) string {
	return prefix + "[" + strconv.Itoa(i) + "]"
}
