package globallogger

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// siteAndStreamFromFilename derives sitename + stream from a JSONL basename.
//
//	example.com.jsonl      → site=example.com, stream=audit
//	example.com.waf.jsonl  → site=example.com, stream=waf
//	uncategorized.jsonl    → site=uncategorized, stream=audit
func siteAndStreamFromFilename(base string) (site string, stream Stream) {
	base = filepath.Base(base)
	stream = StreamAudit
	name := strings.TrimSuffix(base, ".jsonl")
	if strings.HasSuffix(name, ".waf") {
		stream = StreamWAF
		name = strings.TrimSuffix(name, ".waf")
	}
	return name, stream
}

// SiteAndStreamFromFilename derives sitename + stream from a JSONL basename.
func SiteAndStreamFromFilename(base string) (site string, stream Stream) {
	return siteAndStreamFromFilename(base)
}

// IsAuditJSONL reports whether name is a live audit JSONL (not WAF, not rotated).
func IsAuditJSONL(name string) bool {
	if !strings.HasSuffix(name, ".jsonl") {
		return false
	}
	base := strings.TrimSuffix(name, ".jsonl")
	return !strings.HasSuffix(base, ".waf")
}

// AuditRow is the exported parse of one global-logger audit JSONL line.
type AuditRow struct {
	Ts                time.Time
	Path              string
	Querystring       string
	ClientIP          string
	UserAgent         string
	JA4               string
	JA4Overridden     bool
	JA4OverrideHeader string
	Headers           map[string]string
	Status            *int32
	Host              string
	RequestID         string
}

// Header returns a request header value (case-insensitive).
func (r AuditRow) Header(name string) string {
	return headerGet(r.Headers, name)
}

// ParseAuditLine parses one audit JSONL line for the mgt signatures tailer.
func ParseAuditLine(raw []byte) (AuditRow, error) {
	row, err := parseLine(StreamAudit, raw)
	if err != nil {
		return AuditRow{}, err
	}
	return AuditRow{
		Ts:                row.Ts,
		Path:              row.Path,
		Querystring:       row.Querystring,
		ClientIP:          row.RemoteIP,
		UserAgent:         row.UserAgent,
		JA4:               row.JA4,
		JA4Overridden:     row.JA4Overridden,
		JA4OverrideHeader: row.JA4OverrideHeader,
		Headers:           row.Headers,
		Status:            row.Status,
		Host:              row.Host,
		RequestID:         row.RequestID,
	}, nil
}

type parsedRow struct {
	Ts                time.Time
	Method            string
	Path              string
	Querystring       string
	UserAgent         string
	RemoteIP          string
	Referer           string
	HeaderCount       int32
	JA4               string
	JA4H              string
	JA4Overridden     bool
	JA4OverrideHeader string
	Status            *int32
	Host              string
	RequestID         string
	BytesSent         *int64
	Interrupted       *bool
	RuleIDs           []string
	Headers           map[string]string
	Matched           []MatchedRule
	Raw               map[string]any
}

// Synthetic provenance headers — structured fields carry them; strip from headers dump.
const (
	hdrJa4Overridden     = "X-KCaddy-Ja4-Overridden"
	hdrJa4OverrideHeader = "X-KCaddy-Ja4-Override-Header"
)

func parseLine(stream Stream, raw []byte) (parsedRow, error) {
	var top map[string]any
	if err := json.Unmarshal(raw, &top); err != nil {
		return parsedRow{}, err
	}
	if stream == StreamWAF {
		return parseWafHit(top)
	}
	// Prefer waf shape when flat rule_id present without transaction (mixed files).
	if _, hasTx := top["transaction"]; !hasTx {
		if _, hasRule := top["rule_id"]; hasRule {
			return parseWafHit(top)
		}
	}
	return parseAudit(top)
}

func parseAudit(top map[string]any) (parsedRow, error) {
	out := parsedRow{Raw: top, Method: "UNKNOWN", Path: "/"}
	tx, _ := top["transaction"].(map[string]any)
	if tx == nil {
		tx = top
	}

	out.Ts = parseTimestamp(firstString(tx, "timestamp", "time_stamp", "ts"))
	out.RemoteIP = firstString(tx, "client_ip", "remote_ip", "clientIp")
	out.RequestID = firstString(tx, "unique_id", "id", "request_id")

	req, _ := tx["request"].(map[string]any)
	if req != nil {
		out.Method = firstNonEmpty(firstString(req, "method"), out.Method)
		uri := firstString(req, "uri", "url", "path")
		out.Path, out.Querystring = splitURI(uri)
		if out.Path == "" {
			out.Path = "/"
		}
		hdrs := headersFromAny(req["headers"])
		out.JA4Overridden = isTruthyOverride(headerGet(hdrs, hdrJa4Overridden))
		out.JA4OverrideHeader = strings.TrimSpace(headerGet(hdrs, hdrJa4OverrideHeader))
		if !out.JA4Overridden {
			out.JA4OverrideHeader = ""
		}
		// Override-aware JA4 (R7): when overridden, Ja4/JA4 request headers only — no TX fallback.
		// If Ja4 is empty, use the named upstream header value (e.g. X-Edge-Ja4 in e2e).
		if out.JA4Overridden {
			out.JA4 = firstNonEmpty(headerGet(hdrs, "Ja4"), headerGet(hdrs, "JA4"))
			if out.JA4 == "" && out.JA4OverrideHeader != "" {
				out.JA4 = headerGet(hdrs, out.JA4OverrideHeader)
			}
		} else {
			out.JA4 = firstNonEmpty(
				headerGet(hdrs, "Ja4"),
				headerGet(hdrs, "JA4"),
				firstString(req, "ja4"),
				nestedString(tx, "variables", "ja4_fingerprint"),
				nestedString(tx, "variables", "ja4"),
			)
		}
		out.JA4H = firstNonEmpty(
			headerGet(hdrs, "Ja4h"),
			headerGet(hdrs, "JA4H"),
			nestedString(tx, "variables", "ja4h_fingerprint"),
			nestedString(tx, "variables", "ja4h"),
		)
		stripProvenanceHeaders(hdrs)
		out.Headers = hdrs
		out.HeaderCount = int32(len(hdrs))
		out.UserAgent = headerGet(hdrs, "User-Agent")
		out.Referer = headerGet(hdrs, "Referer")
		out.Host = firstNonEmpty(headerGet(hdrs, "Host"), firstString(req, "host"))
	}

	resp, _ := tx["response"].(map[string]any)
	if resp != nil {
		if st := firstInt32(resp, "http_status", "status", "status_code"); st != nil {
			out.Status = st
		}
		if bs := firstInt64(resp, "bytes_sent", "body_length"); bs != nil {
			out.BytesSent = bs
		}
		// Merge response headers into detail map without clobbering request keys unless absent.
		for k, v := range headersFromAny(resp["headers"]) {
			if out.Headers == nil {
				out.Headers = map[string]string{}
			}
			if _, ok := out.Headers[k]; !ok {
				out.Headers[k] = v
			}
		}
	}

	out.Matched, out.RuleIDs = matchedFromMessages(top["messages"])
	if interrupted, ok := tx["interrupted"].(bool); ok {
		out.Interrupted = &interrupted
	}
	return out, nil
}

func parseWafHit(top map[string]any) (parsedRow, error) {
	out := parsedRow{Raw: top, Method: "UNKNOWN", Path: "/"}
	out.Ts = parseTimestamp(firstString(top, "ts", "timestamp", "time_stamp"))
	out.Method = firstNonEmpty(firstString(top, "method"), out.Method)
	uri := firstString(top, "uri", "path", "url")
	out.Path, out.Querystring = splitURI(uri)
	if out.Path == "" {
		out.Path = "/"
	}
	out.RemoteIP = firstString(top, "remote_ip", "client_ip")
	out.JA4 = firstString(top, "ja4")
	out.JA4H = firstString(top, "ja4h")
	out.JA4Overridden = boolFromAny(top["ja4_overridden"]) || isTruthyOverride(firstString(top, "ja4_overridden"))
	out.JA4OverrideHeader = strings.TrimSpace(firstString(top, "ja4_override_header"))
	out.RequestID = firstString(top, "unique_id", "id", "request_id")
	out.Host = firstString(top, "host")
	ruleID := firstString(top, "rule_id")
	if ruleID != "" {
		out.RuleIDs = []string{ruleID}
		mr := MatchedRule{RuleID: strPtr(ruleID)}
		if msg := firstString(top, "rule_msg"); msg != "" {
			mr.RuleMsg = strPtr(msg)
		}
		if sev := firstString(top, "rule_severity"); sev != "" {
			mr.RuleSeverity = strPtr(sev)
		}
		if tags := stringSlice(top["rule_tags"]); len(tags) > 0 {
			mr.RuleTags = tags
		}
		if ph := firstInt32(top, "phase"); ph != nil {
			mr.Phase = ph
		}
		out.Matched = []MatchedRule{mr}
	}
	out.Headers = map[string]string{}
	return out, nil
}

func isTruthyOverride(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1":
		return true
	default:
		return false
	}
}

func boolFromAny(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

// stripProvenanceHeaders removes synthetic X-KCaddy-Ja4-* keys (case-insensitive).
// Keeps Ja4/Ja4h in the dump for raw fidelity.
func stripProvenanceHeaders(h map[string]string) {
	if h == nil {
		return
	}
	for k := range h {
		lk := strings.ToLower(k)
		if lk == strings.ToLower(hdrJa4Overridden) || lk == strings.ToLower(hdrJa4OverrideHeader) {
			delete(h, k)
		}
	}
}

func matchedFromMessages(v any) ([]MatchedRule, []string) {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return nil, nil
	}
	var matched []MatchedRule
	var ids []string
	seen := map[string]struct{}{}
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		details, _ := m["details"].(map[string]any)
		if details == nil {
			details = m
		}
		ruleID := firstString(details, "ruleId", "rule_id", "id")
		mr := MatchedRule{}
		if ruleID != "" {
			mr.RuleID = strPtr(ruleID)
			if _, ok := seen[ruleID]; !ok {
				seen[ruleID] = struct{}{}
				ids = append(ids, ruleID)
			}
		}
		if msg := firstNonEmpty(firstString(m, "message"), firstString(details, "rule_msg", "msg", "data")); msg != "" {
			mr.RuleMsg = strPtr(msg)
		}
		if sev := firstString(details, "severity", "rule_severity"); sev != "" {
			mr.RuleSeverity = strPtr(sev)
		}
		if tags := stringSlice(details["tags"]); len(tags) == 0 {
			tags = stringSlice(details["rule_tags"])
			mr.RuleTags = tags
		} else {
			mr.RuleTags = tags
		}
		if ph := firstInt32(details, "phase"); ph != nil {
			mr.Phase = ph
		}
		matched = append(matched, mr)
	}
	return matched, ids
}

func splitURI(uri string) (path, qs string) {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return "/", ""
	}
	u, err := url.Parse(uri)
	if err != nil {
		if i := strings.IndexByte(uri, '?'); i >= 0 {
			return uri[:i], uri[i+1:]
		}
		return uri, ""
	}
	if u.Path == "" && !strings.HasPrefix(uri, "?") {
		// url.Parse may treat opaque paths oddly; fall back.
		if i := strings.IndexByte(uri, '?'); i >= 0 {
			return uri[:i], uri[i+1:]
		}
		return uri, ""
	}
	path = u.Path
	if path == "" {
		path = "/"
	}
	return path, u.RawQuery
}

func headersFromAny(v any) map[string]string {
	out := map[string]string{}
	switch typed := v.(type) {
	case map[string]any:
		for k, val := range typed {
			out[k] = headerValueString(val)
		}
	case map[string]string:
		for k, val := range typed {
			out[k] = val
		}
	}
	return out
}

func headerValueString(v any) string {
	switch typed := v.(type) {
	case string:
		return typed
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			parts = append(parts, headerValueString(item))
		}
		return strings.Join(parts, ", ")
	case []string:
		return strings.Join(typed, ", ")
	default:
		b, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func headerGet(h map[string]string, name string) string {
	if h == nil {
		return ""
	}
	if v, ok := h[name]; ok {
		return v
	}
	lower := strings.ToLower(name)
	for k, v := range h {
		if strings.ToLower(k) == lower {
			return v
		}
	}
	return ""
}

func parseTimestamp(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Unix(0, 0).UTC()
	}
	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"Mon Jan 2 15:04:05 2006",
		"02/Jan/2006:15:04:05 -0700",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t.UTC()
		}
	}
	if unix, err := strconv.ParseFloat(s, 64); err == nil {
		sec := int64(unix)
		nsec := int64((unix - float64(sec)) * 1e9)
		return time.Unix(sec, nsec).UTC()
	}
	return time.Unix(0, 0).UTC()
}

func firstString(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch typed := v.(type) {
			case string:
				if strings.TrimSpace(typed) != "" {
					return typed
				}
			case float64:
				return strconv.FormatFloat(typed, 'f', -1, 64)
			case json.Number:
				return typed.String()
			}
		}
	}
	return ""
}

func firstInt32(m map[string]any, keys ...string) *int32 {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch typed := v.(type) {
			case float64:
				n := int32(typed)
				return &n
			case int:
				n := int32(typed)
				return &n
			case int32:
				return &typed
			case int64:
				n := int32(typed)
				return &n
			case string:
				if n, err := strconv.ParseInt(typed, 10, 32); err == nil {
					out := int32(n)
					return &out
				}
			case json.Number:
				if n, err := typed.Int64(); err == nil {
					out := int32(n)
					return &out
				}
			}
		}
	}
	return nil
}

func firstInt64(m map[string]any, keys ...string) *int64 {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch typed := v.(type) {
			case float64:
				n := int64(typed)
				return &n
			case int:
				n := int64(typed)
				return &n
			case int64:
				return &typed
			case string:
				if n, err := strconv.ParseInt(typed, 10, 64); err == nil {
					return &n
				}
			case json.Number:
				if n, err := typed.Int64(); err == nil {
					return &n
				}
			}
		}
	}
	return nil
}

func nestedString(m map[string]any, keys ...string) string {
	cur := m
	for i, k := range keys {
		if cur == nil {
			return ""
		}
		if i == len(keys)-1 {
			return firstString(cur, k)
		}
		next, _ := cur[k].(map[string]any)
		cur = next
	}
	return ""
}

func stringSlice(v any) []string {
	switch typed := v.(type) {
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func strPtrNonEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	out := s
	return &out
}
