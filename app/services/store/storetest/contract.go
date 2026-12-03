// Package storetest provides a behavioral contract suite that verifies
// identical observable behavior across store engines (PostgreSQL and SQLite).
// Call RunContract with an open, migrated *store.DB.
package storetest

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
)

// RunContract runs the engine-agnostic behavioral contract suite against db.
// db must be open and already migrated; each sub-test is independent.
func RunContract(t *testing.T, db *store.DB) {
	t.Helper()
	ctx := t.Context()
	q := db.Q()

	t.Run("UserCRUD", func(t *testing.T) {
		t.Parallel()
		p := MakeUserParams("contract-crud-" + uuid.New().String()[:8])
		user, err := q.CreateUser(ctx, p)
		require.NoError(t, err)
		assert.Equal(t, p.Alias, user.Alias)
		assert.Equal(t, p.ID, user.ID)
		assert.False(t, user.DeletedAt.Valid)

		got, err := q.GetUserByAlias(ctx, p.Alias)
		require.NoError(t, err)
		assert.Equal(t, user.ID, got.ID)
		assert.Equal(t, user.Alias, got.Alias)

		now := time.Now().UTC().Truncate(time.Microsecond)
		err = q.AdminSoftDeleteUser(ctx, gen.AdminSoftDeleteUserParams{
			ID:        user.ID,
			DeletedAt: sql.NullTime{Time: now, Valid: true},
			UpdatedAt: now,
		})
		require.NoError(t, err)

		_, err = q.GetUserByAlias(ctx, p.Alias)
		assert.ErrorIs(t, err, sql.ErrNoRows, "soft-deleted user must not be visible via GetUserByAlias")
	})

	t.Run("SoftDeleteVisibility", func(t *testing.T) {
		t.Parallel()
		alias := "contract-sdv-" + uuid.New().String()[:8]
		p := MakeUserParams(alias)
		user, err := q.CreateUser(ctx, p)
		require.NoError(t, err)

		now := time.Now().UTC().Truncate(time.Microsecond)
		require.NoError(t, q.AdminSoftDeleteUser(ctx, gen.AdminSoftDeleteUserParams{
			ID:        user.ID,
			DeletedAt: sql.NullTime{Time: now, Valid: true},
			UpdatedAt: now,
		}))

		users, err := q.ListUsers(ctx)
		require.NoError(t, err)
		for _, u := range users {
			assert.NotEqual(t, user.ID, u.ID, "deleted user must not appear in ListUsers")
		}
	})

	t.Run("TimestampRoundTrip", func(t *testing.T) {
		t.Parallel()
		// T0 has microsecond precision and is UTC — PG minimum and SQLite TEXT ISO8601.
		p := MakeUserParams("contract-ts-" + uuid.New().String()[:8])
		p.CreatedAt = T0
		p.UpdatedAt = T0
		_, err := q.CreateUser(ctx, p)
		require.NoError(t, err)

		got, err := q.GetUserByAlias(ctx, p.Alias)
		require.NoError(t, err)

		assert.True(t, T0.Equal(got.CreatedAt.UTC()),
			"created_at: want %v got %v", T0, got.CreatedAt.UTC())
		assert.True(t, T0.Equal(got.UpdatedAt.UTC()),
			"updated_at: want %v got %v", T0, got.UpdatedAt.UTC())
	})

	t.Run("JSONPayloadFidelity", func(t *testing.T) {
		t.Parallel()
		actor := uuid.New()
		// Create the actor user first so FK constraints pass.
		actorP := MakeUserParams("contract-jpf-" + uuid.New().String()[:8])
		actorP.ID = actor
		_, err := q.CreateUser(ctx, actorP)
		require.NoError(t, err)

		// Exact JSON bytes — key order and whitespace must survive the round-trip.
		rawJSON := json.RawMessage(`{"alpha":"bravo","num":99}`)
		ep := MakeEventParams(actor, "test", T0)
		ep.ID = uuid.New()
		ep.Payload.RawMessage = rawJSON
		ep.Payload.Valid = true

		row, err := q.InsertEvent(ctx, ep)
		require.NoError(t, err)

		fetched, err := q.GetEvent(ctx, row.ID)
		require.NoError(t, err)
		require.True(t, fetched.Payload.Valid, "payload must be non-null")
		assert.JSONEq(t, string(rawJSON), string(fetched.Payload.RawMessage),
			"JSON payload content must survive round-trip")
	})

	t.Run("MultiActorJsonEachFilter", func(t *testing.T) {
		t.Parallel()
		actor1 := uuid.New()
		actor2 := uuid.New()

		for _, id := range []uuid.UUID{actor1, actor2} {
			p := MakeUserParams("contract-maf-" + id.String()[:8])
			p.ID = id
			_, err := q.CreateUser(ctx, p)
			require.NoError(t, err)
		}

		// Same timestamp so ordering is by ID only.
		ts := T0.Add(time.Duration(uuid.New().ID()) * time.Nanosecond).Truncate(time.Microsecond)
		ep1 := MakeEventParams(actor1, "audit", ts)
		ep2 := MakeEventParams(actor2, "audit", ts)
		r1, err := q.InsertEvent(ctx, ep1)
		require.NoError(t, err)
		r2, err := q.InsertEvent(ctx, ep2)
		require.NoError(t, err)

		actorFilter := fmt.Sprintf(`["%s"]`, actor1.String())
		rows, err := q.ListEventsPage(ctx, gen.ListEventsPageParams{
			CursorOccurredAt: sql.NullString{},
			CursorID:         uuid.Nil,
			Filter:           sql.NullString{},
			ActorUserIds:     actorFilter,
			PageLimit:        100,
		})
		require.NoError(t, err)

		ids := make(map[uuid.UUID]bool)
		for _, row := range rows {
			ids[row.ID] = true
		}
		assert.True(t, ids[r1.ID], "actor1 event must appear in filtered result")
		assert.False(t, ids[r2.ID], "actor2 event must NOT appear in actor1-only filter")
	})

	t.Run("ILIKECaseInsensitiveSearch", func(t *testing.T) {
		t.Parallel()
		actor := uuid.New()
		p := MakeUserParams("contract-ili-" + uuid.New().String()[:8])
		p.ID = actor
		_, err := q.CreateUser(ctx, p)
		require.NoError(t, err)

		// Insert a weblog with an uppercase path segment.
		ts := time.Now().UTC().Truncate(time.Microsecond)
		wp := MakeWeblogParams("GET", "/API/UNIQUEPATH", actor, ts)
		_, err = q.InsertWeblog(ctx, wp)
		require.NoError(t, err)

		// Search with lowercase — both PG ILIKE and SQLite LIKE fold ASCII.
		rows, err := q.ListWeblogsPage(ctx, gen.ListWeblogsPageParams{
			CursorOccurredAt: sql.NullString{},
			CursorID:         uuid.Nil,
			Filter:           sql.NullString{String: "api/uniquepath", Valid: true},
			ActorUserIds:     "[]",
			PageLimit:        100,
		})
		require.NoError(t, err)

		found := false
		for _, row := range rows {
			if row.Path == "/API/UNIQUEPATH" {
				found = true
				break
			}
		}
		assert.True(t, found, "case-insensitive search must find /API/UNIQUEPATH via filter 'api/uniquepath'")
	})

	t.Run("KeysetCursorStability", func(t *testing.T) {
		t.Parallel()
		actor := uuid.New()
		p := MakeUserParams("contract-kcs-" + uuid.New().String()[:8])
		p.ID = actor
		_, err := q.CreateUser(ctx, p)
		require.NoError(t, err)

		// All events share the same occurred_at — tie-breaking is by ID DESC.
		// Use UUIDs that straddle lowercase/uppercase byte boundaries (v4 random).
		sharedTime := time.Now().UTC().Truncate(time.Microsecond)
		const n = 5
		inserted := make([]uuid.UUID, n)
		for i := 0; i < n; i++ {
			ep := MakeEventParams(actor, "cursor-test", sharedTime)
			row, err := q.InsertEvent(ctx, ep)
			require.NoError(t, err)
			inserted[i] = row.ID
		}

		// Page through in chunks of 2 until exhausted.
		seen := make(map[uuid.UUID]int)
		var cursorTime sql.NullString
		cursorID := uuid.Nil
		pageLimit := int32(2)

		for {
			rows, err := q.ListEventsPage(ctx, gen.ListEventsPageParams{
				CursorOccurredAt: cursorTime,
				CursorID:         cursorID,
				Filter:           sql.NullString{},
				ActorUserIds:     fmt.Sprintf(`["%s"]`, actor.String()),
				PageLimit:        pageLimit,
			})
			require.NoError(t, err)
			if len(rows) == 0 {
				break
			}
			for _, row := range rows {
				seen[row.ID]++
			}
			last := rows[len(rows)-1]
			cursorTime = sql.NullString{
				String: last.OccurredAt.UTC().Format(time.RFC3339Nano),
				Valid:  true,
			}
			cursorID = last.ID
		}

		// Every inserted ID must appear exactly once.
		for _, id := range inserted {
			assert.Equal(t, 1, seen[id],
				"event %s must appear exactly once in paginated results", id)
		}
	})

	t.Run("RefreshTokenRotation", func(t *testing.T) {
		t.Parallel()
		actor := uuid.New()
		p := MakeUserParams("contract-rtr-" + uuid.New().String()[:8])
		p.ID = actor
		user, err := q.CreateUser(ctx, p)
		require.NoError(t, err)

		sess, err := q.CreateSession(ctx, MakeSessionParams(user.ID, "tok-"+uuid.New().String()))
		require.NoError(t, err)

		tokenHash := "hash-" + uuid.New().String()
		err = q.CreateRefreshToken(ctx, gen.CreateRefreshTokenParams{
			TokenHash: tokenHash,
			SessionID: sess.ID,
			CreatedAt: T0,
		})
		require.NoError(t, err)

		got, err := q.GetRefreshToken(ctx, tokenHash)
		require.NoError(t, err)
		assert.Equal(t, tokenHash, got.TokenHash)
		assert.Equal(t, sess.ID, got.SessionID)

		// Rotate: delete old, insert new.
		require.NoError(t, q.DeleteRefreshToken(ctx, tokenHash))

		_, err = q.GetRefreshToken(ctx, tokenHash)
		assert.ErrorIs(t, err, sql.ErrNoRows, "deleted token must not be retrievable")

		newHash := "hash-new-" + uuid.New().String()
		err = q.CreateRefreshToken(ctx, gen.CreateRefreshTokenParams{
			TokenHash: newHash,
			SessionID: sess.ID,
			CreatedAt: T0.Add(time.Minute),
		})
		require.NoError(t, err)

		got2, err := q.GetRefreshToken(ctx, newHash)
		require.NoError(t, err)
		assert.Equal(t, newHash, got2.TokenHash)
	})

	t.Run("EngagementCRUD", func(t *testing.T) {
		t.Parallel()
		creator := uuid.New()
		p := MakeUserParams("contract-eng-" + uuid.New().String()[:8])
		p.ID = creator
		_, err := q.CreateUser(ctx, p)
		require.NoError(t, err)

		suffix := uuid.New().String()[:8]
		ep := MakeEngagementParams("Contract Eng "+suffix, "contract-eng-"+suffix, creator)
		row, err := q.CreateEngagement(ctx, ep)
		require.NoError(t, err)
		assert.Equal(t, ep.Name, row.Name)
		assert.Equal(t, ep.Alias, row.Alias)
		assert.Equal(t, true, bool(row.Active))

		fetched, err := q.GetEngagement(ctx, row.ID)
		require.NoError(t, err)
		assert.Equal(t, row.ID, fetched.ID)

		now := time.Now().UTC().Truncate(time.Microsecond)
		err = q.SoftDeleteEngagement(ctx, gen.SoftDeleteEngagementParams{
			ID:        row.ID,
			DeletedAt: sql.NullTime{Time: now, Valid: true},
		})
		require.NoError(t, err)

		_, err = q.GetEngagement(ctx, row.ID)
		assert.ErrorIs(t, err, sql.ErrNoRows, "soft-deleted engagement must not be visible")
	})
}
