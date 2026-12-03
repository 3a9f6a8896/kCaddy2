package audit

import "strings"

// email is intentionally omitted — it is PII but not a credential; events are admin-only.
var sensitiveKeys = map[string]struct{}{
	"password": {}, "secret": {}, "token": {}, "credential": {},
	"refresh_token": {}, "access_token": {}, "reset_token": {},
	"dkim_key": {}, "value_encrypted": {}, "enc_secret": {}, "private_key": {}, "signing_key": {},
}

// RedactPayload strips sensitive keys from event payloads (not used for weblogs).
func RedactPayload(payload map[string]any) map[string]any {
	if len(payload) == 0 {
		return payload
	}
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		if isSensitiveKey(k) {
			out[k] = "[redacted]"
			continue
		}
		out[k] = v
	}
	return out
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for sk := range sensitiveKeys {
		if strings.Contains(lower, sk) {
			return true
		}
	}
	return false
}
