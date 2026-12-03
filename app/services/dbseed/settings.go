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

// SeedSettings ensures config document and a sending profile exist.
func SeedSettings(ctx context.Context, db *store.DB) error {
	q := db.Q()

	cfg, err := q.GetSettingsConfig(ctx)
	if err != nil {
		return fmt.Errorf("seed settings: get config: %w", err)
	}
	if cfg.Content == "" || cfg.Content == "# config\n" {
		_, err := q.UpdateSettingsConfig(ctx, gen.UpdateSettingsConfigParams{
			Content: "# kcaddy demo config\napp:\n  name: kcaddy\n",
			Version: "1",
		})
		if err != nil {
			return fmt.Errorf("seed settings: update config: %w", err)
		}
	}

	profiles, err := q.ListSendingProfiles(ctx)
	if err != nil {
		return fmt.Errorf("seed settings: list sending profiles: %w", err)
	}
	if len(profiles) == 0 {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("seed settings: profile uuid: %w", err)
		}
		now := time.Now().UTC()
		_, err = q.CreateSendingProfile(ctx, gen.CreateSendingProfileParams{
			ID:                id,
			Name:              "default",
			FromAddress:       "noreply@example.com",
			AuthEnabled:       stypes.NullBoolInt{Bool: false, Valid: true},
			Domain:            sql.NullString{String: "example.com", Valid: true},
			TransportSecurity: sql.NullString{String: "starttls", Valid: true},
			CreatedAt:         now,
			UpdatedAt:         now,
		})
		if err != nil {
			return fmt.Errorf("seed settings: create sending profile: %w", err)
		}
	}

	return nil
}
