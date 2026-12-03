package engagement

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/sessionnotify"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
)

func (s *Service) dbImportFullBackup(payload api.BackupPayload) (api.BackupImportResult, error) {
	ctx := context.Background()
	if payload.Data == nil {
		return api.BackupImportResult{}, ErrBackupDataRequired
	}
	if !confirmFromData(payload.Data) {
		return api.BackupImportResult{}, ErrBackupDataRequired
	}

	imported, err := s.upsertBackupUsers(ctx, payload.Data.Users)
	if err != nil {
		return api.BackupImportResult{}, err
	}
	n, err := s.upsertBackupEngagements(ctx, payload.Data.Engagements)
	if err != nil {
		return api.BackupImportResult{}, err
	}
	imported += n

	if err := s.revokeAllUserSessions(ctx); err != nil {
		return api.BackupImportResult{}, err
	}

	audit.SystemBackupImport(ctx, "full")
	overwritten := imported
	return api.BackupImportResult{
		Scope:            api.BackupImportResultScopeFull,
		ImportedCount:    imported,
		OverwrittenCount: &overwritten,
		ForcedLogout:     true,
	}, nil
}

func (s *Service) upsertBackupUsers(ctx context.Context, rows *[]map[string]interface{}) (int32, error) {
	if rows == nil {
		return 0, nil
	}
	existingHashes := map[uuid.UUID]string{}
	backupRows, err := s.db.Q().ListUsersForBackup(ctx)
	if err != nil {
		return 0, err
	}
	for _, br := range backupRows {
		existingHashes[br.ID] = br.PasswordHash
	}

	var count int32
	for _, row := range *rows {
		id, err := mapUUID(row, "id")
		if err != nil {
			return count, err
		}
		alias, ok := mapString(row, "alias")
		if !ok {
			return count, fmt.Errorf("user %s: alias required", id)
		}
		passwordHash, ok := mapString(row, "password_hash")
		if !ok {
			if h, exists := existingHashes[id]; exists {
				passwordHash = h
			} else {
				hash, err := store.HashPassword("password")
				if err != nil {
					return count, err
				}
				passwordHash = hash
			}
		}
		var first, last, email sql.NullString
		if v, ok := mapString(row, "first_name"); ok {
			first = sql.NullString{String: v, Valid: true}
		}
		if v, ok := mapString(row, "last_name"); ok {
			last = sql.NullString{String: v, Valid: true}
		}
		if v, ok := mapString(row, "email"); ok {
			email = sql.NullString{String: v, Valid: true}
		}
		if err := s.db.Q().UpsertBackupUser(ctx, gen.UpsertBackupUserParams{
			ID:           id,
			Alias:        alias,
			PasswordHash: passwordHash,
			FirstName:    first,
			LastName:     last,
			Email:        email,
		}); err != nil {
			return count, fmt.Errorf("upsert user %s: %w", id, err)
		}
		count++
	}
	return count, nil
}

func (s *Service) upsertBackupEngagements(ctx context.Context, rows *[]map[string]interface{}) (int32, error) {
	if rows == nil {
		return 0, nil
	}
	var count int32
	for _, row := range *rows {
		id, err := mapUUID(row, "id")
		if err != nil {
			return count, err
		}
		name, ok := mapString(row, "name")
		if !ok {
			return count, fmt.Errorf("engagement %s: name required", id)
		}
		alias, ok := mapString(row, "alias")
		if !ok {
			return count, fmt.Errorf("engagement %s: alias required", id)
		}
		active := mapBool(row, "active", true)

		var customerName, physAddr, contactName, contactEmail, contactPhone, description sql.NullString
		if v, ok := mapString(row, "customer_name"); ok {
			customerName = sql.NullString{String: v, Valid: true}
		}
		if v, ok := mapString(row, "physical_address"); ok {
			physAddr = sql.NullString{String: v, Valid: true}
		}
		if v, ok := mapString(row, "contact_name"); ok {
			contactName = sql.NullString{String: v, Valid: true}
		}
		if v, ok := mapString(row, "contact_email"); ok {
			contactEmail = sql.NullString{String: v, Valid: true}
		}
		if v, ok := mapString(row, "contact_phone"); ok {
			contactPhone = sql.NullString{String: v, Valid: true}
		}
		if v, ok := mapString(row, "description"); ok {
			description = sql.NullString{String: v, Valid: true}
		}
		var createdBy uuid.NullUUID
		if raw, ok := mapString(row, "created_by"); ok {
			if uid, err := uuid.Parse(raw); err == nil {
				createdBy = uuid.NullUUID{UUID: uid, Valid: true}
			}
		}
		var createdAt sql.NullTime
		if raw, ok := mapString(row, "created_at"); ok {
			if t, err := time.Parse(time.RFC3339, raw); err == nil {
				createdAt = sql.NullTime{Time: t, Valid: true}
			}
		}
		if err := s.db.Q().UpsertBackupEngagement(ctx, gen.UpsertBackupEngagementParams{
			ID:              id,
			Name:            name,
			Alias:           alias,
			Active:          stypes.BoolInt(active),
			CustomerName:    customerName,
			PhysicalAddress: physAddr,
			ContactName:     contactName,
			ContactEmail:    contactEmail,
			ContactPhone:    contactPhone,
			Description:     description,
			CreatedBy:       createdBy,
			CreatedAt:       createdAt.Time,
			UpdatedAt:       createdAt.Time,
		}); err != nil {
			return count, fmt.Errorf("upsert engagement %s: %w", id, err)
		}
		count++
	}
	return count, nil
}

func (s *Service) revokeAllUserSessions(ctx context.Context) error {
	userRows, err := s.db.Q().ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range userRows {
		tokens, _ := s.db.Q().ListUserSessionAccessTokens(ctx, u.ID)
		sessionnotify.RevokeSessionsAndNotify(s.notifier, tokens...)
		if err := s.db.Q().DeleteUserSessions(ctx, u.ID); err != nil {
			return err
		}
	}
	return nil
}
