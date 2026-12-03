package storetest

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
)

// T0 is the base timestamp used by fixtures. Truncated to microsecond so
// both PG (µs) and SQLite (TEXT ISO8601) round-trip it unchanged.
var T0 = time.Date(2024, 6, 1, 12, 0, 0, 123456000, time.UTC)

func nullStr(s string) sql.NullString {
	return sql.NullString{String: s, Valid: true}
}

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t, Valid: true}
}

func nullUUID(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: true}
}

func boolIntPtr(b bool) *stypes.BoolInt {
	v := stypes.BoolInt(b)
	return &v
}

// MakeUserParams builds CreateUserParams for a unique alias.
func MakeUserParams(alias string) gen.CreateUserParams {
	return gen.CreateUserParams{
		ID:                    uuid.New(),
		Alias:                 alias,
		PasswordHash:          "$argon2id$stub",
		FirstName:             nullStr("Test"),
		LastName:              nullStr("User"),
		Email:                 nullStr(alias + "@test.example"),
		AccountKind:           "normal",
		IsAdmin:               false,
		RequirePasswordChange: false,
		CreatedAt:             T0,
		UpdatedAt:             T0,
	}
}

// MakeSessionParams builds a session for the given user.
func MakeSessionParams(userID uuid.UUID, token string) gen.CreateSessionParams {
	return gen.CreateSessionParams{
		ID:          uuid.New(),
		UserID:      userID,
		AccessToken: token,
		ExpiresAt:   T0.Add(24 * time.Hour),
		CreatedAt:   T0,
		LastActive:  T0,
	}
}

// MakeEventParams builds InsertEventParams for the given actor UUID.
// occurredAt is passed explicitly so callers control cursor boundary values.
func MakeEventParams(actorID uuid.UUID, category string, occurredAt time.Time) gen.InsertEventParams {
	payload := json.RawMessage(`{"key":"value","num":42}`)
	return gen.InsertEventParams{
		ID:       uuid.New(),
		Category: category,
		Type:     nullStr("test"),
		Severity: nullStr("info"),
		Payload: stypes.NullRawJSON{
			RawMessage: payload,
			Valid:      true,
		},
		Target:         nullStr("/api/test"),
		Authenticated:  boolIntPtr(true),
		ActorUserID:    nullUUID(actorID),
		ActorAlias:     nullStr("actor-alias"),
		ActorSessionID: uuid.NullUUID{},
		SessionLabel:   sql.NullString{},
		OccurredAt:     occurredAt,
	}
}

// MakeWeblogParams builds InsertWeblogParams.
func MakeWeblogParams(method, path string, userID uuid.UUID, occurredAt time.Time) gen.InsertWeblogParams {
	return gen.InsertWeblogParams{
		ID:         uuid.New(),
		Method:     method,
		Path:       path,
		StatusCode: sql.NullInt32{Int32: 200, Valid: true},
		DurationMs: sql.NullInt32{Int32: 5, Valid: true},
		Ip:         nullStr("127.0.0.1"),
		RequestHeaders: stypes.NullRawJSON{
			RawMessage: json.RawMessage(`{"Content-Type":["application/json"]}`),
			Valid:      true,
		},
		UserID:        nullUUID(userID),
		UserAlias:     nullStr("testuser"),
		SessionID:     uuid.NullUUID{},
		SessionLabel:  sql.NullString{},
		Authenticated: true,
		OccurredAt:    occurredAt,
	}
}

// MakeEngagementParams builds CreateEngagementParams.
func MakeEngagementParams(name, alias string, creatorID uuid.UUID) gen.CreateEngagementParams {
	return gen.CreateEngagementParams{
		ID:              uuid.New(),
		Name:            name,
		Alias:           alias,
		Active:          true,
		CustomerName:    nullStr("ACME Corp"),
		PhysicalAddress: sql.NullString{},
		ContactName:     sql.NullString{},
		ContactEmail:    sql.NullString{},
		ContactPhone:    sql.NullString{},
		Description:     sql.NullString{},
		CreatedBy:       nullUUID(creatorID),
		CreatedAt:       T0,
		UpdatedAt:       T0,
	}
}
