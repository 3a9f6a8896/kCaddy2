// Package apikeys manages API key lifecycle (create / list / revoke).
package apikeys

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// keyLen is the number of random bytes in a plaintext API key (→ 64 hex chars).
const keyLen = 32

// prefixLen is the number of plaintext chars stored for fast prefix lookup.
const prefixLen = 8

// Service implements port.APIKeys backed by the database.
type Service struct {
	db *store.DB
}

func NewDBService(db *store.DB) *Service { return &Service{db: db} }

// Create generates a new API key for userID, stores its argon2id hash,
// and returns the plaintext secret exactly once.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, label string, now time.Time) (api.ApiKeyCreated, error) {
	if s.db == nil {
		return api.ApiKeyCreated{}, fmt.Errorf("apikeys: no database")
	}
	q := s.db.Q()

	raw := make([]byte, keyLen)
	if _, err := rand.Read(raw); err != nil {
		return api.ApiKeyCreated{}, fmt.Errorf("apikeys: rand: %w", err)
	}
	plaintext := hex.EncodeToString(raw) // 64-char hex string

	hash, err := store.HashPassword(plaintext)
	if err != nil {
		return api.ApiKeyCreated{}, fmt.Errorf("apikeys: hash: %w", err)
	}

	id := uuid.New()
	prefix := plaintext[:prefixLen]

	if err := q.CreateApiKey(ctx, gen.CreateApiKeyParams{
		ID:         id,
		UserID:     userID,
		SecretHash: hash,
		Prefix:     prefix,
		Label:      label,
		CreatedAt:  now,
	}); err != nil {
		return api.ApiKeyCreated{}, fmt.Errorf("apikeys: insert: %w", err)
	}

	apiID := openapi_types.UUID(id)
	return api.ApiKeyCreated{
		Id:        apiID,
		Label:     label,
		Secret:    plaintext,
		CreatedAt: now,
	}, nil
}

// List returns all API keys for userID (active and revoked), ordered newest first.
func (s *Service) List(ctx context.Context, userID uuid.UUID) (api.ApiKeyList, error) {
	if s.db == nil {
		return api.ApiKeyList{Data: []api.ApiKey{}}, nil
	}
	q := s.db.Q()

	rows, err := q.GetApiKeysByUserID(ctx, userID)
	if err != nil {
		return api.ApiKeyList{}, fmt.Errorf("apikeys: list: %w", err)
	}

	keys := make([]api.ApiKey, 0, len(rows))
	for _, r := range rows {
		keys = append(keys, dbApiKeyToAPI(r))
	}
	return api.ApiKeyList{Data: keys}, nil
}

// Revoke soft-deletes keyID if it belongs to userID.
// Returns port.ErrNotFound if the key does not exist or is not owned by userID.
func (s *Service) Revoke(ctx context.Context, userID uuid.UUID, keyID uuid.UUID, now time.Time) error {
	if s.db == nil {
		return port.ErrNotFound
	}
	q := s.db.Q()

	// Verify ownership before revoking.
	row, err := q.GetApiKeyByID(ctx, gen.GetApiKeyByIDParams{ID: keyID, UserID: userID})
	if err != nil {
		return port.ErrNotFound
	}
	if row.RevokedAt.Valid {
		return port.ErrNotFound // already revoked
	}

	return q.RevokeApiKey(ctx, gen.RevokeApiKeyParams{
		ID:        keyID,
		UserID:    userID,
		RevokedAt: sql.NullTime{Time: now, Valid: true},
	})
}

func dbApiKeyToAPI(r gen.ApiKey) api.ApiKey {
	key := api.ApiKey{
		Id:        openapi_types.UUID(r.ID),
		Label:     r.Label,
		CreatedAt: r.CreatedAt,
	}
	if r.LastUsedAt.Valid {
		t := r.LastUsedAt.Time
		key.LastUsedAt = &t
	}
	if r.RevokedAt.Valid {
		t := r.RevokedAt.Time
		key.RevokedAt = &t
	}
	return key
}
