package caddyconfig

import (
	"fmt"
	"strconv"
	"strings"
)

// SanitizeTriggerPath matches caddycompile trigger path allowlisting (W3 / R14).
func SanitizeTriggerPath(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "/honeypot"
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '_' || r == '~' || r == '/' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "/honeypot"
	}
	return out
}

func effectiveTriggerPath(h HoneypotConfig) string {
	return SanitizeTriggerPath(h.TriggerPath)
}

// ValidateHoneypotFieldValues re-checks scalar honeypot fields after overlay (W1).
func ValidateHoneypotFieldValues(hp *HoneypotConfig, bag *IssueBag) {
	if hp == nil {
		return
	}
	validateHoneypotModeValue(hp.Mode, bag)
	validateHoneypotTriggerPathValue(hp.TriggerPath, bag)
	validateHoneypotIPSourceValue(hp.IPSource, bag)
	validateHoneypotRetainDaysValue(hp.RetainDays, bag)
	validateHoneypotUAHeaderValue(hp.UAHeader, "honeypot.ua_header", "honeypot.ua_header", bag)
}

func validateHoneypotModeValue(mode string, bag *IssueBag) {
	switch mode {
	case "block", "observe", "":
		if mode == "" {
			return
		}
	default:
		bag.Add(Issue{
			Path: "honeypot.mode", Message: "mode must be block or observe", Code: "honeypot.mode_value",
			Received: mode, ReceivedKind: "string",
		})
	}
}

func validateHoneypotTriggerPathValue(path string, bag *IssueBag) {
	if path == "" {
		return
	}
	if !validTriggerPath(path) {
		bag.Add(Issue{
			Path:     "honeypot.trigger_path",
			Message:  "must start with '/', not be '/', and contain no whitespace, '*', '{', '}', or '..'",
			Code:     "honeypot.trigger_path_invalid",
			Received: path, ReceivedKind: "string",
		})
	}
}

func validateHoneypotIPSourceValue(src string, bag *IssueBag) {
	switch src {
	case "remote_ip", "client_ip", "":
		if src == "" {
			return
		}
	default:
		bag.Add(Issue{
			Path: "honeypot.ip_source", Message: "must be remote_ip or client_ip",
			Code: "honeypot.ip_source_value", Received: src, ReceivedKind: "string",
		})
	}
}

func validateHoneypotRetainDaysValue(days int, bag *IssueBag) {
	if days == 0 {
		return
	}
	if days < 1 {
		bag.Add(Issue{
			Path: "honeypot.retain_days", Message: "must be an integer >= 1", Code: "honeypot.retain_days_range",
			Received: strconv.Itoa(days), ReceivedKind: "int",
		})
	}
}

func validateHoneypotUAHeaderValue(header, path, codePrefix string, bag *IssueBag) {
	trimmed := strings.TrimSpace(header)
	if header == "" || trimmed == "" {
		return
	}
	if !isHTTPHeaderToken(trimmed) {
		bag.Add(Issue{
			Path: path, Message: "must be a header token (letters, digits, '-', '_')",
			Code: codePrefix + "_invalid", Received: header, ReceivedKind: "string",
		})
	}
}

// ApplyHoneypotOverlayField applies one honeypot overlay key with decoder-parity issue codes (W1).
func ApplyHoneypotOverlayField(h *HoneypotConfig, key string, val any, bag *IssueBag) {
	switch key {
	case "mode":
		applyHoneypotModeOverlay(h, val, bag)
	case "trigger_path":
		applyHoneypotTriggerPathOverlay(h, val, bag)
	case "ip_source":
		applyHoneypotIPSourceOverlay(h, val, bag)
	case "ua_header":
		applyHoneypotUAHeaderOverlay(h, val, bag)
	case "retain_days":
		applyHoneypotRetainDaysOverlay(h, val, bag)
	default:
		bag.Add(Issue{
			Path: "honeypot." + key, Message: "unknown key", Code: "honeypot.unknown_key",
			Received: key, ReceivedKind: "string",
		})
	}
}

func applyHoneypotModeOverlay(h *HoneypotConfig, val any, bag *IssueBag) {
	s, ok := val.(string)
	if !ok {
		bag.Add(Issue{
			Path: "honeypot.mode", Message: "must be a string", Code: "honeypot.mode_type",
			ReceivedKind: typeName(val),
		})
		return
	}
	switch s {
	case "block", "observe":
		h.Mode = s
	default:
		bag.Add(Issue{
			Path: "honeypot.mode", Message: "mode must be block or observe", Code: "honeypot.mode_value",
			Received: s, ReceivedKind: "string",
		})
	}
}

func applyHoneypotTriggerPathOverlay(h *HoneypotConfig, val any, bag *IssueBag) {
	s, ok := val.(string)
	if !ok {
		bag.Add(Issue{
			Path: "honeypot.trigger_path", Message: "must be a string", Code: "honeypot.trigger_path_type",
			ReceivedKind: typeName(val),
		})
		return
	}
	if !validTriggerPath(s) {
		bag.Add(Issue{
			Path:     "honeypot.trigger_path",
			Message:  "must start with '/', not be '/', and contain no whitespace, '*', '{', '}', or '..'",
			Code:     "honeypot.trigger_path_invalid",
			Received: s, ReceivedKind: "string",
		})
		return
	}
	h.TriggerPath = s
}

func applyHoneypotIPSourceOverlay(h *HoneypotConfig, val any, bag *IssueBag) {
	s, ok := val.(string)
	if !ok {
		bag.Add(Issue{
			Path: "honeypot.ip_source", Message: "must be a string", Code: "honeypot.ip_source_type",
			ReceivedKind: typeName(val),
		})
		return
	}
	switch s {
	case "remote_ip", "client_ip":
		h.IPSource = s
	default:
		bag.Add(Issue{
			Path: "honeypot.ip_source", Message: "must be remote_ip or client_ip",
			Code: "honeypot.ip_source_value", Received: s, ReceivedKind: "string",
		})
	}
}

func applyHoneypotUAHeaderOverlay(h *HoneypotConfig, val any, bag *IssueBag) {
	s, ok := val.(string)
	if !ok {
		bag.Add(Issue{
			Path: "honeypot.ua_header", Message: "must be a string", Code: "honeypot.ua_header_type",
			ReceivedKind: typeName(val),
		})
		return
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		bag.Add(Issue{
			Path: "honeypot.ua_header", Message: "must be a non-empty header name", Code: "honeypot.ua_header_empty",
			Received: s, ReceivedKind: "string",
		})
		return
	}
	if !isHTTPHeaderToken(trimmed) {
		bag.Add(Issue{
			Path: "honeypot.ua_header", Message: "must be a header token (letters, digits, '-', '_')",
			Code: "honeypot.ua_header_invalid", Received: s, ReceivedKind: "string",
		})
		return
	}
	h.UAHeader = trimmed
}

func applyHoneypotRetainDaysOverlay(h *HoneypotConfig, val any, bag *IssueBag) {
	n, ok := asIntOverlay(val)
	if !ok {
		bag.Add(Issue{
			Path: "honeypot.retain_days", Message: "must be an integer", Code: "honeypot.retain_days_type",
			ReceivedKind: typeName(val),
		})
		return
	}
	if n < 1 {
		bag.Add(Issue{
			Path: "honeypot.retain_days", Message: "must be an integer >= 1", Code: "honeypot.retain_days_range",
			Received: strconv.Itoa(n), ReceivedKind: "int",
		})
		return
	}
	h.RetainDays = n
}

func asIntOverlay(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		if t != float64(int(t)) {
			return 0, false
		}
		return int(t), true
	default:
		return 0, false
	}
}

func typeName(v any) string {
	if v == nil {
		return "null"
	}
	return fmt.Sprintf("%T", v)
}
