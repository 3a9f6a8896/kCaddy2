package authctx

import (
	"context"
	"database/sql"

	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Actor is an alias to port.Actor so callers in services/interfaces that already
// use authctx.Actor continue to work without modification.
type Actor = port.Actor

type actorKey struct{}

// WithActor stores actor on ctx for audit and weblog recording.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the actor from ctx when present.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

// SessionLabelFor formats a display label for a session id.
func SessionLabelFor(sessionID uuid.UUID) string {
	s := sessionID.String()
	if len(s) >= 8 {
		return "sess-" + s[:8]
	}
	return s
}

// ActorSQLFields maps an Actor to nullable SQL columns for weblog/event inserts.
func ActorSQLFields(a Actor, present bool) (
	userID uuid.NullUUID,
	alias sql.NullString,
	sessionID uuid.NullUUID,
	sessionLabel sql.NullString,
	authenticated bool,
) {
	if !present {
		return uuid.NullUUID{}, sql.NullString{}, uuid.NullUUID{}, sql.NullString{}, false
	}
	authenticated = true
	userID = uuid.NullUUID{UUID: uuid.UUID(a.UserID), Valid: true}
	alias = sql.NullString{String: a.Alias, Valid: a.Alias != ""}
	if a.SessionID != (openapi_types.UUID{}) {
		sessionID = uuid.NullUUID{UUID: uuid.UUID(a.SessionID), Valid: true}
	}
	if a.SessionLabel != "" {
		sessionLabel = sql.NullString{String: a.SessionLabel, Valid: true}
	}
	return userID, alias, sessionID, sessionLabel, authenticated
}
