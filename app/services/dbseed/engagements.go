package dbseed

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

type engagementFixture struct {
	name  string
	alias string
}

var engagementFixtures = []engagementFixture{
	{name: "Acme Corp", alias: "acme-corp"},
	{name: "Internal Audit", alias: "internal-audit"},
}

// SeedEngagements inserts demo engagements and members when missing.
func SeedEngagements(ctx context.Context, db *store.DB) error {
	q := db.Q()

	admin, err := q.GetUserByAlias(ctx, "admin")
	if err != nil {
		return fmt.Errorf("seed engagements: admin user: %w", err)
	}
	analyst, err := q.GetUserByAlias(ctx, "analyst")
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("seed engagements: analyst user: %w", err)
	}

	for _, fx := range engagementFixtures {
		if _, err := q.GetEngagementByAlias(ctx, fx.alias); err == nil {
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("seed engagements: lookup %q: %w", fx.alias, err)
		}

		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("seed engagements: uuid %q: %w", fx.alias, err)
		}
		now := time.Now().UTC()
		eng, err := q.CreateEngagement(ctx, gen.CreateEngagementParams{
			ID:        id,
			Name:      fx.name,
			Alias:     fx.alias,
			Active:    true,
			CreatedBy: uuid.NullUUID{UUID: admin.ID, Valid: true},
			CreatedAt: now,
			UpdatedAt: now,
		})
		if err != nil {
			return fmt.Errorf("seed engagements: create %q: %w", fx.alias, err)
		}

		if err := q.UpsertEngagementMember(ctx, gen.UpsertEngagementMemberParams{
			EngagementID:   eng.ID,
			UserID:         admin.ID,
			EngagementRole: "admin",
		}); err != nil {
			return fmt.Errorf("seed engagements: member admin: %w", err)
		}

		if analyst.ID != uuid.Nil {
			_ = q.UpsertEngagementMember(ctx, gen.UpsertEngagementMemberParams{
				EngagementID:   eng.ID,
				UserID:         analyst.ID,
				EngagementRole: "user",
			})
		}
	}

	return nil
}
