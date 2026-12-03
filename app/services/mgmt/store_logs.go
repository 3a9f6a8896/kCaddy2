package mgmt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

func (s *Service) dbListLogs(ctx context.Context, f ListLogsFilter) ([]LogEntry, *string, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	// Wide fetch then filter/cursor in-process (adequate for seed + operator volumes).
	rows, err := s.db.Q().ListMgmtLogs(ctx, 500)
	if err != nil {
		return nil, nil, err
	}
	var out []LogEntry
	for _, row := range rows {
		e := genMgmtLogToEntry(row)
		if !matchLogFilter(e, f) {
			continue
		}
		out = append(out, e)
	}
	if f.Cursor != "" {
		idx := -1
		for i, e := range out {
			if e.ID.String() == f.Cursor {
				idx = i
				break
			}
		}
		if idx >= 0 {
			out = out[idx+1:]
		}
	}
	var next *string
	if len(out) > limit {
		n := out[limit-1].ID.String()
		next = &n
		out = out[:limit]
	}
	return out, next, nil
}

func (s *Service) dbGetLog(ctx context.Context, id uuid.UUID) (LogEntry, error) {
	row, err := s.db.Q().GetMgmtLog(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return LogEntry{}, ErrNotFound
	}
	if err != nil {
		return LogEntry{}, err
	}
	return genMgmtLogToEntry(row), nil
}

func matchLogFilter(e LogEntry, f ListLogsFilter) bool {
	if e.DeletedAt != nil {
		return false
	}
	if f.Site != "" && (e.Site == nil || *e.Site != f.Site) {
		return false
	}
	if f.SiteGroup != "" && (e.SiteGroup == nil || *e.SiteGroup != f.SiteGroup) {
		return false
	}
	if f.Tags != "" {
		want := strings.Split(f.Tags, ",")
		ok := false
		for _, w := range want {
			w = strings.TrimSpace(w)
			for _, t := range e.Tags {
				if t == w {
					ok = true
					break
				}
			}
		}
		if !ok {
			return false
		}
	}
	if f.Q != "" {
		q := strings.ToLower(f.Q)
		blob := strings.ToLower(e.Method + " " + e.Path + " " + e.Querystring + " " + e.UserAgent)
		if e.Host != nil {
			blob += " " + strings.ToLower(*e.Host)
		}
		if !strings.Contains(blob, q) {
			return false
		}
	}
	return true
}

func genMgmtLogToEntry(row gen.MgmtLog) LogEntry {
	e := LogEntry{
		ID:          row.ID,
		Method:      row.Method,
		Path:        row.Path,
		Querystring: row.Querystring,
		UserAgent:   row.UserAgent,
		RemoteIP:    row.RemoteIp,
		Referrer:    row.Referrer,
		HeaderCount: row.HeaderCount,
		JA4:         row.Ja4,
		Tags:        row.Tags,
		OccurredAt:  row.OccurredAt,
		CreatedAt:   row.CreatedAt,
	}
	if row.Site.Valid {
		s := row.Site.String
		e.Site = &s
	}
	if row.SiteGroup.Valid {
		s := row.SiteGroup.String
		e.SiteGroup = &s
	}
	if row.StatusCode.Valid {
		v := row.StatusCode.Int32
		e.StatusCode = &v
	}
	if row.DurationMs.Valid {
		v := row.DurationMs.Int32
		e.DurationMs = &v
	}
	if row.RequestID.Valid {
		s := row.RequestID.String
		e.RequestID = &s
	}
	if row.BytesIn.Valid {
		v := row.BytesIn.Int64
		e.BytesIn = &v
	}
	if row.BytesOut.Valid {
		v := row.BytesOut.Int64
		e.BytesOut = &v
	}
	if row.TlsVersion.Valid {
		s := row.TlsVersion.String
		e.TLSVersion = &s
	}
	if row.Host.Valid {
		s := row.Host.String
		e.Host = &s
	}
	if row.DeletedAt.Valid {
		t := row.DeletedAt.Time
		e.DeletedAt = &t
	}
	if row.HeadersSample.Valid && len(row.HeadersSample.RawMessage) > 0 {
		var m map[string]any
		if json.Unmarshal(row.HeadersSample.RawMessage, &m) == nil {
			e.HeadersSample = m
		}
	}
	return e
}
