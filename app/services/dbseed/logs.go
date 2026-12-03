package dbseed

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
)

// SeedLogs inserts sample weblogs and append-only events when tables are empty.
func SeedLogs(ctx context.Context, db *store.DB) error {
	q := db.Q()

	events, err := q.ListEvents(ctx)
	if err != nil {
		return fmt.Errorf("seed logs: list events: %w", err)
	}
	if len(events) == 0 {
		authTrue := stypes.BoolInt(true)
		now := time.Now().UTC()
		for _, ev := range []struct {
			category, typ, severity string
		}{
			{"auth", "auth.login.success", "info"},
			{"admin.users", "admin.user.create", "info"},
			{"system", "system.startup", "info"},
		} {
			id, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("seed logs: event uuid: %w", err)
			}
			_, err = q.InsertEvent(ctx, gen.InsertEventParams{
				ID:       id,
				Category: ev.category,
				Type:     sql.NullString{String: ev.typ, Valid: true},
				Severity: sql.NullString{String: ev.severity, Valid: true},
				// Payload left unset: PG TEXT + stypes.NullRawJSON cannot Scan string→[]byte.
				Target:        sql.NullString{String: "seed", Valid: true},
				Authenticated: &authTrue,
				OccurredAt:    now,
			})
			if err != nil {
				return fmt.Errorf("seed logs: insert event: %w", err)
			}
		}
	}

	weblogs, err := q.ListWeblogs(ctx)
	if err != nil {
		return fmt.Errorf("seed logs: list weblogs: %w", err)
	}
	if len(weblogs) == 0 {
		now := time.Now().UTC()
		for _, wl := range []struct {
			method, path, ip string
			status, ms       int32
		}{
			{"GET", "/api/v1/me", "127.0.0.1", 200, 12},
			{"POST", "/api/v1/auth/login", "10.0.0.1", 200, 45},
			{"GET", "/api/v1/admin/users", "10.0.0.2", 200, 88},
		} {
			id, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("seed logs: weblog uuid: %w", err)
			}
			_, err = q.InsertWeblog(ctx, gen.InsertWeblogParams{
				ID:         id,
				Method:     wl.method,
				Path:       wl.path,
				StatusCode: sql.NullInt32{Int32: wl.status, Valid: true},
				DurationMs: sql.NullInt32{Int32: wl.ms, Valid: true},
				Ip:         sql.NullString{String: wl.ip, Valid: true},
				OccurredAt: now,
			})
			if err != nil {
				return fmt.Errorf("seed logs: insert weblog: %w", err)
			}
		}
	}

	if err := SeedMgmtLogs(ctx, db); err != nil {
		return err
	}

	return nil
}

// SeedMgmtLogs inserts ≥3 Global Logger rows when mgmt_logs is empty.
func SeedMgmtLogs(ctx context.Context, db *store.DB) error {
	q := db.Q()
	existing, err := q.ListMgmtLogs(ctx, 1)
	if err != nil {
		return fmt.Errorf("seed mgmt logs: list: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}
	now := time.Now().UTC()
	site := sql.NullString{String: "example.com", Valid: true}
	for i := 0; i < 3; i++ {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("seed mgmt logs: uuid: %w", err)
		}
		sc := sql.NullInt32{Int32: 200, Valid: true}
		_, err = q.InsertMgmtLog(ctx, gen.InsertMgmtLogParams{
			ID:          id,
			Method:      "GET",
			Path:        fmt.Sprintf("/demo/%d", i),
			Querystring: "",
			UserAgent:   "kcaddy-e2e",
			RemoteIp:    "127.0.0.1",
			Referrer:    "",
			HeaderCount: 4,
			Ja4:         "",
			Site:        site,
			StatusCode:  sc,
			Tags:        []string{"seed"},
			OccurredAt:  now.Add(-time.Duration(i) * time.Minute),
			CreatedAt:   now,
		})
		if err != nil {
			return fmt.Errorf("seed mgmt logs: insert: %w", err)
		}
	}
	return nil
}
