package globallogger

import (
	"encoding/json"
	"time"
)

// WafHit is one compact CRS hit NDJSON record (Accepted Design).
type WafHit struct {
	ID                string   `json:"id"`
	Ts                string   `json:"ts"`
	Site              string   `json:"site"`
	AuditOffset       int64    `json:"audit_offset"`
	RuleID            string   `json:"rule_id"`
	RuleMsg           string   `json:"rule_msg,omitempty"`
	RuleSeverity      string   `json:"rule_severity,omitempty"`
	RuleTags          []string `json:"rule_tags,omitempty"`
	Phase             *int     `json:"phase,omitempty"`
	URI               string   `json:"uri,omitempty"`
	Method            string   `json:"method,omitempty"`
	RemoteIP          string   `json:"remote_ip,omitempty"`
	JA4               string   `json:"ja4,omitempty"`
	JA4H              string   `json:"ja4h,omitempty"`
	JA4Overridden     bool     `json:"ja4_overridden,omitempty"`
	JA4OverrideHeader string   `json:"ja4_override_header,omitempty"`
	UniqueID          string   `json:"unique_id,omitempty"`
}

func wafHitFromParsed(site string, auditOffset int64, row parsedRow, mr MatchedRule) WafHit {
	id := ""
	if u, err := newUUIDv7(); err == nil {
		id = u
	}
	ts := row.Ts
	if ts.IsZero() {
		ts = time.Unix(0, 0).UTC()
	}
	uri := row.Path
	if row.Querystring != "" {
		uri = row.Path + "?" + row.Querystring
	}
	hit := WafHit{
		ID:                id,
		Ts:                ts.UTC().Format(time.RFC3339Nano),
		Site:              site,
		AuditOffset:       auditOffset,
		URI:               uri,
		Method:            row.Method,
		RemoteIP:          row.RemoteIP,
		JA4:               row.JA4,
		JA4H:              row.JA4H,
		JA4Overridden:     row.JA4Overridden,
		JA4OverrideHeader: row.JA4OverrideHeader,
		UniqueID:          row.RequestID,
	}
	if mr.RuleID != nil {
		hit.RuleID = *mr.RuleID
	}
	if mr.RuleMsg != nil {
		hit.RuleMsg = *mr.RuleMsg
	}
	if mr.RuleSeverity != nil {
		hit.RuleSeverity = *mr.RuleSeverity
	}
	if len(mr.RuleTags) > 0 {
		hit.RuleTags = append([]string(nil), mr.RuleTags...)
	}
	if mr.Phase != nil {
		p := int(*mr.Phase)
		hit.Phase = &p
	}
	return hit
}

func encodeWafHitLine(h WafHit) ([]byte, error) {
	b, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
