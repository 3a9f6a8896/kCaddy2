package logs

import (
	"database/sql"
	"encoding/json"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

func parseHeaderMap(raw stypes.NullRawJSON) map[string]string {
	if !raw.Valid || len(raw.RawMessage) == 0 {
		return nil
	}
	var headers map[string]string
	if err := json.Unmarshal(raw.RawMessage, &headers); err != nil {
		return nil
	}
	return headers
}

func listWeblogsPageRowToAPI(r gen.ListWeblogsPageRow, includeDetail bool) api.Weblog {
	return weblogRowToAPI(
		r.ID, r.Method, r.Path, r.StatusCode, r.DurationMs, r.Ip, r.RequestHeaders,
		r.UserID, r.UserAlias, r.SessionID, r.SessionLabel, bool(r.Authenticated), r.OccurredAt,
		includeDetail,
	)
}

func getWeblogRowToAPI(r gen.GetWeblogRow) api.Weblog {
	return weblogRowToAPI(
		r.ID, r.Method, r.Path, r.StatusCode, r.DurationMs, r.Ip, r.RequestHeaders,
		r.UserID, r.UserAlias, r.SessionID, r.SessionLabel, bool(r.Authenticated), r.OccurredAt,
		true,
	)
}

func weblogRowToAPI(
	id uuid.UUID,
	method, path string,
	statusCode, durationMs sql.NullInt32,
	ip sql.NullString,
	requestHeaders stypes.NullRawJSON,
	userID uuid.NullUUID,
	userAlias sql.NullString,
	sessionID uuid.NullUUID,
	sessionLabel sql.NullString,
	authenticated bool,
	occurredAt time.Time,
	includeDetail bool,
) api.Weblog {
	w := api.Weblog{
		Id:         openapi_types.UUID(id),
		Method:     method,
		Path:       path,
		OccurredAt: occurredAt,
	}
	if ip.Valid {
		w.SourceIp = &ip.String
	}
	if statusCode.Valid {
		v := statusCode.Int32
		w.StatusCode = &v
	}
	if durationMs.Valid {
		v := durationMs.Int32
		w.DurationMs = &v
	}
	headers := parseHeaderMap(requestHeaders)
	if ua, ok := headers["User-Agent"]; ok && ua != "" {
		w.UserAgent = &ua
	}
	if ref, ok := headers["Referer"]; ok && ref != "" {
		w.Referrer = &ref
	}
	if userID.Valid {
		uid := openapi_types.UUID(userID.UUID)
		w.UserId = &uid
	}
	if userAlias.Valid {
		w.UserAlias = &userAlias.String
	}
	if sessionID.Valid {
		sid := openapi_types.UUID(sessionID.UUID)
		w.SessionId = &sid
	}
	if sessionLabel.Valid {
		w.SessionLabel = &sessionLabel.String
	}
	w.Authenticated = &authenticated
	if includeDetail {
		if params := BuildRequestParams(path, headers); params != nil {
			w.RequestParams = &params
		}
	}
	return w
}

func listEventsPageRowToAPI(r gen.ListEventsPageRow, includeDetail bool) api.Event {
	return eventRowToAPI(
		r.ID, r.Category, r.Type, r.Severity, r.Payload, r.Target, boolIntPtrToBoolPtr(r.Authenticated),
		r.ActorUserID, r.ActorAlias, r.ActorSessionID, r.SessionLabel, r.OccurredAt,
		includeDetail,
	)
}

func getEventRowToAPI(r gen.GetEventRow) api.Event {
	return eventRowToAPI(
		r.ID, r.Category, r.Type, r.Severity, r.Payload, r.Target, boolIntPtrToBoolPtr(r.Authenticated),
		r.ActorUserID, r.ActorAlias, r.ActorSessionID, r.SessionLabel, r.OccurredAt,
		true,
	)
}

func eventRowToAPI(
	id uuid.UUID,
	category string,
	typ, severity sql.NullString,
	payload stypes.NullRawJSON,
	target sql.NullString,
	authenticated *bool,
	actorUserID uuid.NullUUID,
	actorAlias sql.NullString,
	actorSessionID uuid.NullUUID,
	sessionLabel sql.NullString,
	occurredAt time.Time,
	includeDetail bool,
) api.Event {
	e := api.Event{
		Id:         openapi_types.UUID(id),
		Category:   api.LogEventCategory(category),
		OccurredAt: occurredAt,
	}
	if authenticated != nil {
		e.Authenticated = authenticated
	}
	if typ.Valid {
		e.Type = &typ.String
	}
	if severity.Valid {
		sev := api.EventSeverity(severity.String)
		e.Severity = &sev
	}
	if target.Valid {
		e.Target = &target.String
	}
	if actorUserID.Valid {
		uid := openapi_types.UUID(actorUserID.UUID)
		e.ActorUserId = &uid
	}
	if actorAlias.Valid {
		e.ActorAlias = &actorAlias.String
	}
	if actorSessionID.Valid {
		sid := openapi_types.UUID(actorSessionID.UUID)
		e.ActorSessionId = &sid
	}
	if sessionLabel.Valid {
		e.SessionLabel = &sessionLabel.String
	}
	if includeDetail && payload.Valid {
		var m map[string]interface{}
		if err := json.Unmarshal(payload.RawMessage, &m); err == nil {
			e.Payload = &m
		}
	}
	return e
}

func boolIntPtrToBoolPtr(p *stypes.BoolInt) *bool {
	if p == nil {
		return nil
	}
	v := bool(*p)
	return &v
}
