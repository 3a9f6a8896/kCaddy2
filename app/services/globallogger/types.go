// Package globallogger queries Coraza audit/hit JSONL via DuckDB.
package globallogger

import (
	"errors"
	"time"
)

// ErrNotBuilt is returned when Open/List/Get/Count run without the duckdb build tag.
var ErrNotBuilt = errors.New("globallogger: DuckDB support not compiled in (build with -tags duckdb and CGO_ENABLED=1)")

// ErrNotFound is returned when a detail id does not match any row.
var ErrNotFound = errors.New("globallogger: log row not found")

// Stream identifies the JSONL source for a row.
type Stream string

const (
	StreamAudit Stream = "audit"
	StreamWAF   Stream = "waf"
	StreamAll   Stream = "all"
)

const (
	// DefaultLimit is the OpenAPI default page size.
	DefaultLimit int32 = 100
	// MaxLimit caps unbounded scans.
	MaxLimit int32 = 500
)

// SiteIndex maps canonical sitename → group (empty string = no group / null in API).
type SiteIndex map[string]string

// ListParams are list filters (OpenAPI ListMgmtLogsParams).
type ListParams struct {
	Site   string
	Group  string
	From   *time.Time
	To     *time.Time
	Q      string
	Stream Stream // audit|waf|all; empty defaults to audit
	Limit  int32
	Offset int64
	Cursor string
}

// CountResult is a count-only snapshot of ingested JSONL (one StreamAll ingest).
type CountResult struct {
	RequestsTotal int64
	WafHitsTotal  int64
}

// ListResult is one page of list rows plus meta.
type ListResult struct {
	Data           []ListItem
	Limit          int32
	Offset         int64
	NextCursor     *string
	Total          *int64
	SkippedCorrupt int32
	Warning        *string
	// SourceFiles is whole-directory audit/waf file counts under global-logger/,
	// independent of this page's filters/limit/offset. Always populated
	// by List (zeros when the directory is missing/unreadable).
	SourceFiles *SourceFiles
}

// ListItem is one Global Logger list row (OpenAPI MgmtLogListItem shape).
type ListItem struct {
	ID          string
	Ts          time.Time
	Site        *string
	Group       *string
	Method      string
	Path        string
	Querystring *string
	UserAgent   *string
	RemoteIP    *string
	Referer     *string
	HeaderCount *int32
	JA4         *string
	Stream      Stream
	Status      *int32
	Host        *string
	RequestID   *string
	BytesSent   *int64
	Interrupted *bool
	RuleIDs     []string
	File        *string
	Offset      *int64
}

// MatchedRule is a compact matched-rule entry on detail.
type MatchedRule struct {
	RuleID       *string
	RuleMsg      *string
	RuleSeverity *string
	RuleTags     []string
	Phase        *int32
}

// Detail is list fields plus sanitized headers / raw / matched rules.
// JA4H + override provenance are detail-only (not on ListItem / public list contract).
type Detail struct {
	ListItem
	JA4H              *string
	JA4Overridden     bool // required on detail API; false when provenance absent
	JA4OverrideHeader *string
	Headers           map[string]string
	Raw               map[string]any
	MatchedRules      []MatchedRule
}
