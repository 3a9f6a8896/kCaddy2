package httpapi

import (
	"errors"
	"net/http"
	"os"
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// ListMgmtLogs handles GET /api/v1/mgmt/logs.
func (h *APIHandler) ListMgmtLogs(w http.ResponseWriter, r *http.Request, params api.ListMgmtLogsParams) {
	if h == nil || h.cfg == nil || !h.cfg.MgmtLogsBindAllowsLiveBodies() {
		writeAPIError(w, http.StatusForbidden, "mgmt_logs_public_bind_required",
			"live /mgmt/logs requires loopback server.host or server.allow_public_mgmt_logs: true (D078)")
		return
	}
	if h.globalLogger == nil {
		writeAPIError(w, http.StatusNotImplemented, "duckdb_required",
			"Global Logger requires a binary built with -tags duckdb and CGO_ENABLED=1")
		return
	}

	lp := globallogger.ListParams{}
	if params.Site != nil {
		lp.Site = *params.Site
	}
	// Prefer dedicated `group` when set; else map union `site_group`.
	if params.Group != nil {
		lp.Group = *params.Group
	} else if params.SiteGroup != nil {
		lp.Group = *params.SiteGroup
	}
	if params.From != nil {
		lp.From = params.From
	}
	if params.To != nil {
		lp.To = params.To
	}
	if params.Q != nil {
		lp.Q = *params.Q
	} else if params.Filter != nil {
		lp.Q = string(*params.Filter)
	}
	if params.Stream != nil {
		lp.Stream = globallogger.Stream(string(*params.Stream))
	}
	if params.Limit != nil {
		lp.Limit = *params.Limit
	}
	if params.Offset != nil {
		lp.Offset = *params.Offset
	}
	if params.Cursor != nil {
		lp.Cursor = string(*params.Cursor)
	}

	result, err := h.globalLogger.List(r.Context(), lp)
	if err != nil {
		if errors.Is(err, globallogger.ErrNotBuilt) {
			writeAPIError(w, http.StatusNotImplemented, "duckdb_required",
				"Global Logger requires a binary built with -tags duckdb and CGO_ENABLED=1")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to list logs")
		return
	}

	out := api.MgmtLogList{
		Data:   make([]api.MgmtLog, 0, len(result.Data)),
		Limit:  &result.Limit,
		Offset: &result.Offset,
	}
	if result.NextCursor != nil {
		out.NextCursor = result.NextCursor
	}
	if result.Total != nil {
		out.Total = result.Total
	}
	if result.SkippedCorrupt > 0 {
		sc := result.SkippedCorrupt
		out.SkippedCorrupt = &sc
	}
	if result.Warning != nil {
		out.Warning = result.Warning
	}
	out.SourceFiles = toAPISourceFiles(result.SourceFiles)
	for _, item := range result.Data {
		out.Data = append(out.Data, toAPIMgmtLog(item))
	}
	writeAPIJSON(w, http.StatusOK, out)
}

// GetMgmtLog handles GET /api/v1/mgmt/logs/{mgmtLogId}.
func (h *APIHandler) GetMgmtLog(w http.ResponseWriter, r *http.Request, mgmtLogId api.MgmtLogId) {
	if h == nil || h.cfg == nil || !h.cfg.MgmtLogsBindAllowsLiveBodies() {
		writeAPIError(w, http.StatusForbidden, "mgmt_logs_public_bind_required",
			"live /mgmt/logs requires loopback server.host or server.allow_public_mgmt_logs: true (D078)")
		return
	}
	if h.globalLogger == nil {
		writeAPIError(w, http.StatusNotImplemented, "duckdb_required",
			"Global Logger requires a binary built with -tags duckdb and CGO_ENABLED=1")
		return
	}
	id := mgmtLogId.String()
	if strings.TrimSpace(id) == "" || id == uuid.Nil.String() {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "mgmtLogId required")
		return
	}

	detail, err := h.globalLogger.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, globallogger.ErrNotBuilt) {
			writeAPIError(w, http.StatusNotImplemented, "duckdb_required",
				"Global Logger requires a binary built with -tags duckdb and CGO_ENABLED=1")
			return
		}
		if errors.Is(err, globallogger.ErrNotFound) {
			writeAPIError(w, http.StatusNotFound, "not_found", "log row not found")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to get log")
		return
	}

	base := toAPIMgmtLog(detail.ListItem)
	out := api.MgmtLogDetail{
		BytesWritten:      detail.BytesSent,
		DurationMs:        base.DurationMs,
		HeaderCount:       detail.HeaderCount,
		Host:              detail.Host,
		Id:                base.Id,
		Ja4:               detail.JA4,
		Ja4h:              detail.JA4H,
		Ja4Overridden:     detail.JA4Overridden,
		Ja4OverrideHeader: detail.JA4OverrideHeader,
		Method:            base.Method,
		OccurredAt:        base.OccurredAt,
		Path:              base.Path,
		Querystring:       base.Querystring,
		Referrer:          base.Referrer,
		RemoteIp:          base.RemoteIp,
		RequestId:         detail.RequestID,
		Site:              base.Site,
		SiteGroup:         base.SiteGroup,
		SiteId:            base.SiteId,
		StatusCode:        base.StatusCode,
		Tags:              base.Tags,
		UserAgent:         base.UserAgent,
	}
	if len(detail.Headers) > 0 {
		entries := make([]api.HeaderEntry, 0, len(detail.Headers))
		for name, value := range detail.Headers {
			entries = append(entries, api.HeaderEntry{Name: name, Value: value})
		}
		out.Headers = &entries
	}
	if detail.Raw != nil {
		raw := detail.Raw
		out.Raw = &raw
	}
	if len(detail.MatchedRules) > 0 {
		rules := make([]api.MgmtMatchedRule, 0, len(detail.MatchedRules))
		for _, mr := range detail.MatchedRules {
			rules = append(rules, api.MgmtMatchedRule{
				Phase:        mr.Phase,
				RuleId:       mr.RuleID,
				RuleMsg:      mr.RuleMsg,
				RuleSeverity: mr.RuleSeverity,
				RuleTags:     slicePtr(mr.RuleTags),
			})
		}
		out.MatchedRules = &rules
	}
	writeAPIJSON(w, http.StatusOK, out)
}

func toAPIMgmtLog(item globallogger.ListItem) api.MgmtLog {
	id, err := uuid.Parse(item.ID)
	if err != nil {
		// Deterministic fallback if a non-UUID internal id ever appears.
		id = uuid.NewSHA1(uuid.NameSpaceOID, []byte(item.ID))
	}
	out := api.MgmtLog{
		Id:          openapi_types.UUID(id),
		Method:      item.Method,
		OccurredAt:  item.Ts,
		Path:        item.Path,
		Querystring: derefStr(item.Querystring),
		Referrer:    derefStr(item.Referer),
		RemoteIp:    derefStr(item.RemoteIP),
		Site:        derefStr(item.Site),
		SiteGroup:   item.Group,
		StatusCode:  item.Status,
		UserAgent:   derefStr(item.UserAgent),
	}
	return out
}

// toAPISourceFiles maps the whole-directory audit/waf counts. Every
// list response carries source_files, including empty-safe/no-store pages, so
// FE chrome can always render counts; nil input still maps to a zero-value
// struct rather than a nil pointer on the wire.
func toAPISourceFiles(sf *globallogger.SourceFiles) *api.MgmtLogSourceFiles {
	if sf == nil {
		sf = &globallogger.SourceFiles{}
	}
	total := sf.Total
	dirExists := sf.DirectoryExists
	scannedAt := sf.ScannedAt
	scope := api.Directory
	out := &api.MgmtLogSourceFiles{
		Audit:           sf.Audit,
		Waf:             sf.Waf,
		Total:           &total,
		DirectoryExists: &dirExists,
		ScannedAt:       &scannedAt,
		AuditBytes:      &sf.AuditBytes,
		WafBytes:        &sf.WafBytes,
		NewestMtime:     sf.NewestMtime,
		OldestMtime:     sf.OldestMtime,
		Scope:           &scope,
	}
	return out
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func slicePtr(s []string) *[]string {
	if len(s) == 0 {
		return nil
	}
	out := s
	return &out
}

// newGlobalLoggerService builds the Global Logger service from env + optional redirector YAML.
func newGlobalLoggerService() *globallogger.Service {
	opts := []globallogger.Option{}
	if cache, err := globallogger.ResolveCachePath(); err == nil {
		// Prefer in-memory for correctness across file rotations; cache path reserved for ops.
		_ = cache
	}
	doc, err := globallogger.LoadRedirectorDocument(os.Getenv(globallogger.EnvRedirectorConfig))
	if err == nil && doc != nil {
		opts = append(opts, globallogger.WithSiteIndex(globallogger.SiteIndexFromDocument(doc)))
		cfgPath := os.Getenv(globallogger.EnvRedirectorConfig)
		if cfgPath == "" {
			cfgPath = "config/kcaddy.yaml"
		}
		dir := globallogger.ResolveGlobalLoggerDir(cfgPath, doc)
		if dir != "" {
			opts = append(opts, globallogger.WithLogDir(dir))
		}
	} else if dir := strings.TrimSpace(os.Getenv(globallogger.EnvLogDir)); dir != "" {
		opts = append(opts, globallogger.WithLogDir(dir))
	}
	return globallogger.New(opts...)
}
