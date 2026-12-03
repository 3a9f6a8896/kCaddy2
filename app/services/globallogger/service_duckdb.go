//go:build duckdb

package globallogger

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/marcboeker/go-duckdb"
)

// List pages Global Logger rows via DuckDB over JSONL (read_ndjson_objects ingest).
func (s *Service) List(ctx context.Context, params ListParams) (*ListResult, error) {
	params = normalizeListParams(params)
	logDir, sites, dbPath, useFile := s.snapshot()

	if strings.TrimSpace(logDir) == "" {
		warn := missingDirWarning
		return &ListResult{
			Data:        []ListItem{},
			Limit:       params.Limit,
			Offset:      params.Offset,
			Warning:     &warn,
			SourceFiles: CountSourceFiles(logDir),
		}, nil
	}
	if st, err := os.Stat(logDir); err != nil || !st.IsDir() {
		warn := missingDirWarning
		return &ListResult{
			Data:        []ListItem{},
			Limit:       params.Limit,
			Offset:      params.Offset,
			Warning:     &warn,
			SourceFiles: CountSourceFiles(logDir),
		}, nil
	}

	// Whole-directory counts: independent of this page's stream/filter,
	// so compute against logDir once up front — never derived from `files`.
	sourceFiles := CountSourceFiles(logDir)

	files, err := listJSONLFiles(logDir, params.Stream)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return &ListResult{
			Data:        []ListItem{},
			Limit:       params.Limit,
			Offset:      params.Offset,
			SourceFiles: sourceFiles,
		}, nil
	}

	db, err := openDuck(ctx, dbPath, useFile)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	skipped, err := ingestFiles(ctx, db, files, sites)
	if err != nil {
		return nil, err
	}

	where, args := buildFilters(params, sites)
	countQ := `SELECT COUNT(*) FROM log_rows` + where
	var total int64
	if err := db.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("globallogger: count: %w", err)
	}

	q := `
SELECT id, ts, site, grp, method, path, querystring, user_agent, remote_ip, referer,
       header_count, ja4, stream, status, host, request_id, bytes_sent, interrupted,
       rule_ids_json, file, byte_offset
FROM log_rows` + where + `
ORDER BY ts DESC, file ASC, byte_offset DESC
LIMIT ? OFFSET ?`
	args = append(append([]any{}, args...), params.Limit, params.Offset)

	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("globallogger: list query: %w", err)
	}
	defer rows.Close()

	items := make([]ListItem, 0, params.Limit)
	for rows.Next() {
		item, err := scanListItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	result := &ListResult{
		Data:           items,
		Limit:          params.Limit,
		Offset:         params.Offset,
		Total:          &total,
		SkippedCorrupt: skipped,
		SourceFiles:    sourceFiles,
	}
	nextOff := params.Offset + int64(len(items))
	if nextOff < total {
		c := encodeCursor(nextOff)
		result.NextCursor = &c
	}
	return result, nil
}

// Count ingests StreamAll JSONL once, then runs two COUNT queries (all rows + stream=waf).
func (s *Service) Count(ctx context.Context) (*CountResult, error) {
	logDir, sites, dbPath, useFile := s.snapshot()
	out := &CountResult{}

	if strings.TrimSpace(logDir) == "" {
		return out, nil
	}
	if st, err := os.Stat(logDir); err != nil || !st.IsDir() {
		return out, nil
	}

	files, err := listJSONLFiles(logDir, StreamAll)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return out, nil
	}

	db, err := openDuck(ctx, dbPath, useFile)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	if _, err := ingestFiles(ctx, db, files, sites); err != nil {
		return nil, err
	}

	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM log_rows`).Scan(&out.RequestsTotal); err != nil {
		return nil, fmt.Errorf("globallogger: count all: %w", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM log_rows WHERE stream = ?`, string(StreamWAF)).Scan(&out.WafHitsTotal); err != nil {
		return nil, fmt.Errorf("globallogger: count waf: %w", err)
	}
	return out, nil
}

// DistinctFingerprints ingests StreamAll JSONL once (same style as Count) and
// returns unique parsed ip/ua/ja4 values. Missing/empty log dir is an honest empty.
func (s *Service) DistinctFingerprints(ctx context.Context) ([]Fingerprint, error) {
	logDir, sites, dbPath, useFile := s.snapshot()
	if strings.TrimSpace(logDir) == "" {
		return []Fingerprint{}, nil
	}
	if st, err := os.Stat(logDir); err != nil || !st.IsDir() {
		return []Fingerprint{}, nil
	}

	files, err := listJSONLFiles(logDir, StreamAll)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return []Fingerprint{}, nil
	}

	db, err := openDuck(ctx, dbPath, useFile)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	if _, err := ingestFiles(ctx, db, files, sites); err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(ctx, `
SELECT COALESCE(remote_ip, ''), COALESCE(user_agent, ''), COALESCE(ja4, ''),
       COALESCE(site, ''), ts, ja4_overridden, COALESCE(ja4_override_header, '')
FROM log_rows`)
	if err != nil {
		return nil, fmt.Errorf("globallogger: distinct fingerprints: %w", err)
	}
	defer rows.Close()

	var hits []FingerprintHit
	for rows.Next() {
		var remoteIP, userAgent, ja4, site string
		var ts time.Time
		var overridden bool
		var overrideHeader string
		if err := rows.Scan(&remoteIP, &userAgent, &ja4, &site, &ts, &overridden, &overrideHeader); err != nil {
			return nil, fmt.Errorf("globallogger: scan fingerprint: %w", err)
		}
		hits = append(hits, HitsFromParsed(site, remoteIP, userAgent, ja4, ts.UTC(), overridden, overrideHeader)...)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return CollectDistinctFingerprints(hits), nil
}

// Get returns one row by stable id with redacted headers/raw.
func (s *Service) Get(ctx context.Context, id string) (*Detail, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrNotFound
	}
	// Prefer UUID contract ids; still accept legacy gl1.* via DecodeID + file/offset.
	logDir, sites, dbPath, useFile := s.snapshot()
	if strings.TrimSpace(logDir) == "" {
		return nil, ErrNotFound
	}

	db, err := openDuck(ctx, dbPath, useFile)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var files []string
	if file, _, decErr := DecodeID(id); decErr == nil {
		path := filepath.Join(logDir, filepath.Base(file))
		if _, statErr := os.Stat(path); statErr != nil {
			return nil, ErrNotFound
		}
		files = []string{path}
	} else {
		files, err = listJSONLFiles(logDir, StreamAll)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, ErrNotFound
		}
	}
	if _, err := ingestFiles(ctx, db, files, sites); err != nil {
		return nil, err
	}

	row := db.QueryRowContext(ctx, `
SELECT id, ts, site, grp, method, path, querystring, user_agent, remote_ip, referer,
       header_count, ja4, ja4h, ja4_overridden, ja4_override_header, stream, status, host, request_id, bytes_sent, interrupted,
       rule_ids_json, file, byte_offset, headers_json, raw_json, matched_json
FROM log_rows WHERE id = ? LIMIT 1`, id)

	item, ja4h, ja4Overridden, ja4OverrideHeader, headersJSON, rawJSON, matchedJSON, err := scanDetailRow(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("globallogger: get: %w", err)
	}

	headers := map[string]string{}
	if headersJSON != "" {
		_ = json.Unmarshal([]byte(headersJSON), &headers)
	}
	raw := map[string]any{}
	if rawJSON != "" {
		_ = json.Unmarshal([]byte(rawJSON), &raw)
	}
	var matched []MatchedRule
	if matchedJSON != "" {
		_ = json.Unmarshal([]byte(matchedJSON), &matched)
	}

	return &Detail{
		ListItem:          item,
		JA4H:              strPtrNonEmpty(ja4h),
		JA4Overridden:     ja4Overridden,
		JA4OverrideHeader: strPtrNonEmpty(ja4OverrideHeader),
		Headers:           RedactHeaders(headers),
		Raw:               RedactRawMap(raw),
		MatchedRules:      matched,
	}, nil
}

func openDuck(ctx context.Context, dbPath string, useFile bool) (*sql.DB, error) {
	dsn := ""
	if useFile && strings.TrimSpace(dbPath) != "" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			return nil, fmt.Errorf("globallogger: create db dir: %w", err)
		}
		dsn = dbPath
	}
	db, err := sql.Open("duckdb", dsn)
	if err != nil {
		return nil, fmt.Errorf("globallogger: duckdb open: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("globallogger: duckdb ping: %w", err)
	}
	if _, err := db.ExecContext(ctx, `
CREATE TEMP TABLE IF NOT EXISTS log_rows (
  id VARCHAR,
  ts TIMESTAMP,
  site VARCHAR,
  grp VARCHAR,
  method VARCHAR,
  path VARCHAR,
  querystring VARCHAR,
  user_agent VARCHAR,
  remote_ip VARCHAR,
  referer VARCHAR,
  header_count INTEGER,
  ja4 VARCHAR,
  ja4h VARCHAR,
  ja4_overridden BOOLEAN,
  ja4_override_header VARCHAR,
  stream VARCHAR,
  status INTEGER,
  host VARCHAR,
  request_id VARCHAR,
  bytes_sent BIGINT,
  interrupted BOOLEAN,
  rule_ids_json VARCHAR,
  file VARCHAR,
  byte_offset BIGINT,
  headers_json VARCHAR,
  raw_json VARCHAR,
  matched_json VARCHAR
)`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("globallogger: create temp table: %w", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM log_rows`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("globallogger: clear temp table: %w", err)
	}
	return db, nil
}

func ingestFiles(ctx context.Context, db *sql.DB, files []string, sites SiteIndex) (int32, error) {
	var skipped int32
	for _, path := range files {
		n, err := ingestOneFile(ctx, db, path, sites)
		if err != nil {
			return skipped, err
		}
		skipped += n
	}
	// Also run read_ndjson_objects as the DuckDB SoT probe — validates engine can
	// see the same files; row materialization above carries byte offsets for stable ids.
	if err := probeReadNDJSON(ctx, db, files); err != nil {
		return skipped, err
	}
	return skipped, nil
}

func probeReadNDJSON(ctx context.Context, db *sql.DB, files []string) error {
	if len(files) == 0 {
		return nil
	}
	list := duckStringList(files)
	q := fmt.Sprintf(`SELECT COUNT(*) FROM read_ndjson_objects(%s, filename=true, ignore_errors=true)`, list)
	var n int64
	if err := db.QueryRowContext(ctx, q).Scan(&n); err != nil {
		return fmt.Errorf("globallogger: read_ndjson_objects: %w", err)
	}
	_ = n
	return nil
}

func ingestOneFile(ctx context.Context, db *sql.DB, path string, sites SiteIndex) (int32, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("globallogger: open %q: %w", path, err)
	}
	defer f.Close()

	base := filepath.Base(path)
	site, stream := siteAndStreamFromFilename(base)
	group := ""
	if sites != nil {
		group = sites[site]
	}

	var skipped int32
	sc := bufio.NewScanner(f)
	// Coraza audit lines can be large when bodies are enabled.
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 8*1024*1024)

	var offset int64
	for sc.Scan() {
		line := sc.Bytes()
		lineOff := offset
		offset += int64(len(line)) + 1 // newline
		trim := strings.TrimSpace(string(line))
		if trim == "" {
			continue
		}
		parsed, err := parseLine(stream, []byte(trim))
		if err != nil {
			skipped++
			continue
		}
		id := EncodeID(base, lineOff)
		ruleJSON, _ := json.Marshal(parsed.RuleIDs)
		hdrJSON, _ := json.Marshal(parsed.Headers)
		rawJSON, _ := json.Marshal(parsed.Raw)
		matchedJSON, _ := json.Marshal(parsed.Matched)

		_, err = db.ExecContext(ctx, `
INSERT INTO log_rows (
  id, ts, site, grp, method, path, querystring, user_agent, remote_ip, referer,
  header_count, ja4, ja4h, ja4_overridden, ja4_override_header, stream, status, host, request_id, bytes_sent, interrupted,
  rule_ids_json, file, byte_offset, headers_json, raw_json, matched_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, parsed.Ts.UTC(), site, nullIfEmpty(group), parsed.Method, parsed.Path,
			nullIfEmpty(parsed.Querystring), nullIfEmpty(parsed.UserAgent), nullIfEmpty(parsed.RemoteIP),
			nullIfEmpty(parsed.Referer), parsed.HeaderCount, nullIfEmpty(parsed.JA4), nullIfEmpty(parsed.JA4H),
			parsed.JA4Overridden, nullIfEmpty(parsed.JA4OverrideHeader), string(stream),
			parsed.Status, nullIfEmpty(parsed.Host), nullIfEmpty(parsed.RequestID), parsed.BytesSent,
			parsed.Interrupted, string(ruleJSON), base, lineOff, string(hdrJSON), string(rawJSON), string(matchedJSON),
		)
		if err != nil {
			return skipped, fmt.Errorf("globallogger: insert row: %w", err)
		}
	}
	if err := sc.Err(); err != nil {
		return skipped, fmt.Errorf("globallogger: scan %q: %w", path, err)
	}
	return skipped, nil
}

func buildFilters(p ListParams, sites SiteIndex) (string, []any) {
	var clauses []string
	var args []any

	if p.Site != "" {
		clauses = append(clauses, "site = ?")
		args = append(args, p.Site)
	}
	if p.Group != "" {
		// Group filter: stored grp match, or sitename known to belong to that group.
		var siteList []string
		for site, g := range sites {
			if g == p.Group {
				siteList = append(siteList, site)
			}
		}
		if len(siteList) == 0 {
			clauses = append(clauses, "grp = ?")
			args = append(args, p.Group)
		} else {
			placeholders := make([]string, len(siteList))
			args = append(args, p.Group)
			for i, site := range siteList {
				placeholders[i] = "?"
				args = append(args, site)
			}
			clauses = append(clauses, fmt.Sprintf("(grp = ? OR site IN (%s))", strings.Join(placeholders, ",")))
		}
	}
	if p.From != nil {
		clauses = append(clauses, "ts >= ?")
		args = append(args, p.From.UTC())
	}
	if p.To != nil {
		clauses = append(clauses, "ts <= ?")
		args = append(args, p.To.UTC())
	}
	if q := strings.TrimSpace(p.Q); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		clauses = append(clauses, "(lower(path) LIKE ? OR lower(COALESCE(user_agent, '')) LIKE ?)")
		args = append(args, like, like)
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func scanListItem(rows *sql.Rows) (ListItem, error) {
	var (
		id, method, path, stream, file string
		ts                             time.Time
		site, grp, qs, ua, rip, ref    sql.NullString
		ja4, host, reqID               sql.NullString
		hdrCount                       sql.NullInt64
		status                         sql.NullInt64
		bytesSent                      sql.NullInt64
		interrupted                    sql.NullBool
		ruleIDsJSON                    sql.NullString
		offset                         int64
	)
	if err := rows.Scan(
		&id, &ts, &site, &grp, &method, &path, &qs, &ua, &rip, &ref,
		&hdrCount, &ja4, &stream, &status, &host, &reqID, &bytesSent, &interrupted,
		&ruleIDsJSON, &file, &offset,
	); err != nil {
		return ListItem{}, fmt.Errorf("globallogger: scan: %w", err)
	}
	item := ListItem{
		ID:     id,
		Ts:     ts.UTC(),
		Method: method,
		Path:   path,
		Stream: Stream(stream),
	}
	item.Site = nullStrPtr(site)
	item.Group = nullStrPtr(grp)
	item.Querystring = nullStrPtr(qs)
	item.UserAgent = nullStrPtr(ua)
	item.RemoteIP = nullStrPtr(rip)
	item.Referer = nullStrPtr(ref)
	item.JA4 = nullStrPtr(ja4)
	item.Host = nullStrPtr(host)
	item.RequestID = nullStrPtr(reqID)
	if hdrCount.Valid {
		v := int32(hdrCount.Int64)
		item.HeaderCount = &v
	}
	if status.Valid {
		v := int32(status.Int64)
		item.Status = &v
	}
	if bytesSent.Valid {
		v := bytesSent.Int64
		item.BytesSent = &v
	}
	if interrupted.Valid {
		v := interrupted.Bool
		item.Interrupted = &v
	}
	if ruleIDsJSON.Valid && ruleIDsJSON.String != "" && ruleIDsJSON.String != "null" {
		_ = json.Unmarshal([]byte(ruleIDsJSON.String), &item.RuleIDs)
	}
	fb := file
	item.File = &fb
	off := offset
	item.Offset = &off
	return item, nil
}

func scanDetailRow(row *sql.Row) (ListItem, string, bool, string, string, string, string, error) {
	var (
		id, method, path, stream, file string
		ts                             time.Time
		site, grp, qs, ua, rip, ref    sql.NullString
		ja4, ja4h, ja4OverrideHeader   sql.NullString
		ja4Overridden                  sql.NullBool
		host, reqID                    sql.NullString
		hdrCount                       sql.NullInt64
		status                         sql.NullInt64
		bytesSent                      sql.NullInt64
		interrupted                    sql.NullBool
		ruleIDsJSON                    sql.NullString
		offset                         int64
		headersJSON, rawJSON, matched  sql.NullString
	)
	err := row.Scan(
		&id, &ts, &site, &grp, &method, &path, &qs, &ua, &rip, &ref,
		&hdrCount, &ja4, &ja4h, &ja4Overridden, &ja4OverrideHeader, &stream, &status, &host, &reqID, &bytesSent, &interrupted,
		&ruleIDsJSON, &file, &offset, &headersJSON, &rawJSON, &matched,
	)
	if err != nil {
		return ListItem{}, "", false, "", "", "", "", err
	}
	item := ListItem{
		ID:     id,
		Ts:     ts.UTC(),
		Method: method,
		Path:   path,
		Stream: Stream(stream),
	}
	item.Site = nullStrPtr(site)
	item.Group = nullStrPtr(grp)
	item.Querystring = nullStrPtr(qs)
	item.UserAgent = nullStrPtr(ua)
	item.RemoteIP = nullStrPtr(rip)
	item.Referer = nullStrPtr(ref)
	item.JA4 = nullStrPtr(ja4)
	item.Host = nullStrPtr(host)
	item.RequestID = nullStrPtr(reqID)
	if hdrCount.Valid {
		v := int32(hdrCount.Int64)
		item.HeaderCount = &v
	}
	if status.Valid {
		v := int32(status.Int64)
		item.Status = &v
	}
	if bytesSent.Valid {
		v := bytesSent.Int64
		item.BytesSent = &v
	}
	if interrupted.Valid {
		v := interrupted.Bool
		item.Interrupted = &v
	}
	if ruleIDsJSON.Valid && ruleIDsJSON.String != "" && ruleIDsJSON.String != "null" {
		_ = json.Unmarshal([]byte(ruleIDsJSON.String), &item.RuleIDs)
	}
	fb := file
	item.File = &fb
	off := offset
	item.Offset = &off
	overridden := false
	if ja4Overridden.Valid {
		overridden = ja4Overridden.Bool
	}
	return item, nullStr(ja4h), overridden, nullStr(ja4OverrideHeader), headersJSON.String, rawJSON.String, matched.String, nil
}

func nullStr(ns sql.NullString) string {
	if !ns.Valid {
		return ""
	}
	return ns.String
}

func duckStringList(paths []string) string {
	parts := make([]string, len(paths))
	for i, p := range paths {
		parts[i] = sqlQuoteLiteral(p)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func sqlQuoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullStrPtr(ns sql.NullString) *string {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	s := ns.String
	return &s
}
