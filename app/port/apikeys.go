package port

import (
	"context"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/google/uuid"
)

// APIKeys manages API key lifecycle for the client-credential flow.
type APIKeys interface {
	Create(ctx context.Context, userID uuid.UUID, label string, now time.Time) (api.ApiKeyCreated, error)
	List(ctx context.Context, userID uuid.UUID) (api.ApiKeyList, error)
	Revoke(ctx context.Context, userID uuid.UUID, keyID uuid.UUID, now time.Time) error
}
