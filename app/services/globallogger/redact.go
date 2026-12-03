package globallogger

import "strings"

// sensitiveHeaderNames are redacted on detail responses by default.
var sensitiveHeaderNames = map[string]struct{}{
	"authorization": {},
	"cookie":        {},
	"set-cookie":    {},
}

const redactedValue = "[REDACTED]"

// RedactHeaders returns a copy of headers with Authorization/Cookie/Set-Cookie redacted.
// Header lookup is case-insensitive; output keys preserve the first-seen casing.
func RedactHeaders(in map[string]string) map[string]string {
	if in == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if _, sens := sensitiveHeaderNames[strings.ToLower(k)]; sens {
			out[k] = redactedValue
			continue
		}
		out[k] = v
	}
	return out
}

// RedactRawMap walks a parsed audit/hit object and redacts sensitive header maps in place
// (request/response headers). Bodies are left as-is when present (operators enable
// request_body_access knowingly); header secrets are always stripped.
func RedactRawMap(raw map[string]any) map[string]any {
	if raw == nil {
		return map[string]any{}
	}
	out := deepCopyMap(raw)
	redactHeadersInRaw(out)
	return out
}

func redactHeadersInRaw(m map[string]any) {
	if m == nil {
		return
	}
	for k, v := range m {
		lk := strings.ToLower(k)
		switch typed := v.(type) {
		case map[string]any:
			if lk == "headers" {
				m[k] = redactHeaderAnyMap(typed)
				continue
			}
			redactHeadersInRaw(typed)
		case []any:
			for _, item := range typed {
				if child, ok := item.(map[string]any); ok {
					redactHeadersInRaw(child)
				}
			}
		}
	}
}

func redactHeaderAnyMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if _, sens := sensitiveHeaderNames[strings.ToLower(k)]; sens {
			out[k] = redactedValue
			continue
		}
		out[k] = v
	}
	return out
}

func deepCopyMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch typed := v.(type) {
		case map[string]any:
			out[k] = deepCopyMap(typed)
		case []any:
			cp := make([]any, len(typed))
			for i, item := range typed {
				if child, ok := item.(map[string]any); ok {
					cp[i] = deepCopyMap(child)
				} else {
					cp[i] = item
				}
			}
			out[k] = cp
		default:
			out[k] = v
		}
	}
	return out
}
