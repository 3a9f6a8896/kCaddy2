package settings

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"os"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/3a9f6a8896/kcaddy2/app/services/sessionnotify"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
)

// PerformConfigReload validates stored config, writes to disk, revokes all sessions,
// and clears pending_reload. The process is NOT restarted — settings that require
// restart (port, host, transport) take effect on next manual process restart.
// Most security/rate-limit settings are applied on next request once written to disk.
func (s *Service) PerformConfigReload(ctx context.Context) error {
	if s.db == nil {
		return ErrAsyncUnavailable
	}
	cfg := s.dbGetConfig(ctx)
	result := s.ValidateConfig(api.ConfigUpdate{Content: cfg.Content})
	if !result.Valid {
		return fmt.Errorf("config validation failed")
	}

	if s.configPath != "" {
		if err := os.WriteFile(s.configPath, []byte(cfg.Content), 0o644); err != nil {
			return fmt.Errorf("write config: %w", err)
		}
	}

	userRows, err := s.db.Q().ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range userRows {
		tokens, _ := s.db.Q().ListUserSessionAccessTokens(ctx, u.ID)
		sessionnotify.RevokeSessionsAndNotify(s.notifier, tokens...)
		_ = s.db.Q().DeleteUserSessions(ctx, u.ID)
	}

	_ = s.db.Q().ClearSettingsConfigPendingReload(ctx)
	audit.AdminConfigReload(ctx, s.configPath)
	return nil
}

// PerformSecretRotate re-encrypts or generates a new secret value.
func (s *Service) PerformSecretRotate(ctx context.Context, secretKey string) error {
	if s.db == nil {
		return ErrAsyncUnavailable
	}
	if _, err := s.dbGetSecretStatus(ctx, secretKey); err != nil {
		return ErrSecretNotFound
	}
	plain, err := s.nextRotatedSecretPlain(ctx, secretKey)
	if err != nil {
		return err
	}
	enc, err := auth.EncryptSecret(plain)
	if err != nil {
		return err
	}
	if err := s.db.Q().UpsertSecretValue(ctx, gen.UpsertSecretValueParams{
		Key:            secretKey,
		ValueEncrypted: enc,
	}); err != nil {
		return err
	}
	now := time.Now().UTC()
	_, _ = s.db.Q().UpsertSecret(ctx, gen.UpsertSecretParams{
		Key:       secretKey,
		IsSet:     true,
		LastSetAt: sql.NullTime{Time: now, Valid: true},
	})
	audit.AdminSecretRotate(ctx, secretKey)
	return nil
}

func (s *Service) nextRotatedSecretPlain(ctx context.Context, secretKey string) (string, error) {
	if row, err := s.db.Q().GetSecretValue(ctx, secretKey); err == nil {
		plain, err := auth.DecryptSecret(row.ValueEncrypted)
		if err == nil && plain != "" {
			return plain, nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("rotate secret: %w", err)
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}
