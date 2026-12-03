package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"

	"github.com/3a9f6a8896/kcaddy2/app/services/authctx"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
)

// DBRecorder persists events to PostgreSQL.
type DBRecorder struct {
	db *store.DB
}

// NewDBRecorder returns a DB-backed recorder.
func NewDBRecorder(db *store.DB) *DBRecorder {
	return &DBRecorder{db: db}
}

// Record inserts an append-only event and runs the post-record hook.
func (d *DBRecorder) Record(ctx context.Context, entry Entry) {
	entry.Payload = RedactPayload(entry.Payload)
	var payload stypes.NullRawJSON
	if len(entry.Payload) > 0 {
		b, err := json.Marshal(entry.Payload)
		if err == nil {
			payload = stypes.NullRawJSON{RawMessage: b, Valid: true}
		}
	}
	var typ, sev sql.NullString
	if entry.Type != "" {
		typ = sql.NullString{String: entry.Type, Valid: true}
	}
	if entry.Severity != "" {
		sev = sql.NullString{String: entry.Severity, Valid: true}
	}
	var target sql.NullString
	if entry.Target != nil {
		target = sql.NullString{String: *entry.Target, Valid: true}
	}
	authenticated := stypes.BoolInt(entry.Authenticated)
	actorUserID, actorAlias, actorSessionID, sessionLabel, _ := authctx.ActorSQLFields(authctx.Actor{}, false)
	var actorAuth bool
	if actor, ok := authctx.ActorFrom(ctx); ok {
		actorUserID, actorAlias, actorSessionID, sessionLabel, actorAuth = authctx.ActorSQLFields(actor, true)
		if entry.Authenticated {
			authenticated = true
		} else {
			authenticated = stypes.BoolInt(actorAuth)
		}
	}

	row, err := d.db.Q().InsertEvent(ctx, gen.InsertEventParams{
		Category:       entry.Category,
		Type:           typ,
		Severity:       sev,
		Payload:        payload,
		Target:         target,
		Authenticated:  &authenticated,
		ActorUserID:    actorUserID,
		ActorAlias:     actorAlias,
		ActorSessionID: actorSessionID,
		SessionLabel:   sessionLabel,
	})
	if err != nil {
		slog.Warn("audit: insert event", "err", err, "type", entry.Type)
		return
	}
	if afterRecord != nil {
		afterRecord(row.ID.String(), entry.Category)
	}
}
