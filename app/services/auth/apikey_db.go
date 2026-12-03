package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

const clientTokenExpiry = time.Hour

// ExchangeAPIKey satisfies port.Auth.
func (s *Service) ExchangeAPIKey(apiKey string) (api.ClientTokenResult, error) {
	if s.db == nil {
		return api.ClientTokenResult{}, ErrInvalidCredentials
	}
	if len(apiKey) < 8 {
		return api.ClientTokenResult{}, ErrInvalidCredentials
	}

	ctx := context.Background()
	q := s.db.Q()
	now := time.Now().UTC()

	prefix := apiKey[:8]
	candidates, err := q.GetApiKeysByPrefix(ctx, gen.GetApiKeysByPrefixParams{
		Prefix:    prefix,
		ExpiresAt: sql.NullTime{Time: now, Valid: true},
	})
	if err != nil {
		return api.ClientTokenResult{}, ErrInvalidCredentials
	}

	var matched *gen.ApiKey
	for i := range candidates {
		if err := store.VerifyPassword(apiKey, candidates[i].SecretHash); err == nil {
			matched = &candidates[i]
			break
		}
	}
	if matched == nil {
		return api.ClientTokenResult{}, ErrInvalidCredentials
	}

	// Create session for the key's owner.
	sess, err := s.dbCreateClientSession(ctx, q, matched.UserID, now)
	if err != nil {
		return api.ClientTokenResult{}, err
	}

	// Mint client refresh token with a new family.
	refreshToken := dbRandomToken()
	family := uuid.New().String()
	if err := q.CreateClientRefreshToken(ctx, gen.CreateClientRefreshTokenParams{
		TokenHash:  refreshToken,
		SessionID:  sess.ID,
		Family:     sql.NullString{String: family, Valid: true},
		Generation: 0,
		CreatedAt:  now,
	}); err != nil {
		return api.ClientTokenResult{}, fmt.Errorf("auth: store client refresh token: %w", err)
	}

	// Best-effort: touch last-used timestamp; don't fail the exchange on error.
	_ = q.TouchApiKeyLastUsed(ctx, gen.TouchApiKeyLastUsedParams{
		ID:         matched.ID,
		LastUsedAt: sql.NullTime{Time: now, Valid: true},
	})

	expiresIn := int32(clientTokenExpiry.Seconds())
	return api.ClientTokenResult{
		AccessToken:  sess.AccessToken,
		ExpiresIn:    expiresIn,
		RefreshToken: refreshToken,
		TokenType:    api.ClientTokenResultTokenTypeBearer,
	}, nil
}

// RefreshClientToken satisfies port.Auth.
func (s *Service) RefreshClientToken(refreshToken string) (api.ClientTokenRefreshResult, error) {
	if s.db == nil {
		return api.ClientTokenRefreshResult{}, ErrUnauthorized
	}

	ctx := context.Background()
	q := s.db.Q()
	now := time.Now().UTC()

	rt, err := q.GetRefreshToken(ctx, refreshToken)
	if err != nil {
		return api.ClientTokenRefreshResult{}, ErrUnauthorized
	}
	if !rt.Family.Valid {
		return api.ClientTokenRefreshResult{}, ErrUnauthorized // browser token, not client
	}
	if bool(rt.IsRevoked) {
		// Replay detected: revoke the entire family to protect the legitimate holder.
		_ = q.RevokeTokenFamily(ctx, rt.Family)
		return api.ClientTokenRefreshResult{}, port.ErrTokenReplayed
	}

	// Get the user from the associated session (may be expired; we reissue below).
	oldSess, err := q.GetSessionByID(ctx, gen.GetSessionByIDParams{
		ID:  rt.SessionID,
		Now: now.Add(-clientTokenExpiry * 24), // allow recently expired sessions
	})
	var userID uuid.UUID
	if err != nil {
		// Session gone; look up user via a broader approach — fall back to user from token.
		// This path means the session expired but the refresh token is still valid.
		// Re-fetch via refresh token's session_id reference directly.
		// Since GetSessionByID requires unexpired, we need a direct user lookup.
		// Simplified: deny if session is gone (security-conservative).
		_ = q.MarkRefreshTokenRevoked(ctx, refreshToken)
		return api.ClientTokenRefreshResult{}, ErrUnauthorized
	}
	userID = oldSess.UserID

	// Rotate: mark old token revoked, create new one.
	if err := q.MarkRefreshTokenRevoked(ctx, refreshToken); err != nil {
		return api.ClientTokenRefreshResult{}, fmt.Errorf("auth: revoke old client token: %w", err)
	}

	newSess, err := s.dbCreateClientSession(ctx, q, userID, now)
	if err != nil {
		return api.ClientTokenRefreshResult{}, err
	}

	newRefreshToken := dbRandomToken()
	if err := q.CreateClientRefreshToken(ctx, gen.CreateClientRefreshTokenParams{
		TokenHash:  newRefreshToken,
		SessionID:  newSess.ID,
		Family:     rt.Family,
		Generation: rt.Generation + 1,
		CreatedAt:  now,
	}); err != nil {
		return api.ClientTokenRefreshResult{}, fmt.Errorf("auth: store rotated client token: %w", err)
	}

	expiresIn := int32(clientTokenExpiry.Seconds())
	return api.ClientTokenRefreshResult{
		AccessToken:  newSess.AccessToken,
		ExpiresIn:    expiresIn,
		RefreshToken: newRefreshToken,
		TokenType:    api.ClientTokenRefreshResultTokenTypeBearer,
	}, nil
}

// dbCreateClientSession creates a short-lived session without a browser refresh token.
func (s *Service) dbCreateClientSession(ctx context.Context, q gen.Querier, userID uuid.UUID, now time.Time) (gen.Session, error) {
	expires := now.Add(clientTokenExpiry)
	sessionID := uuid.New()

	roles, _ := q.GetUserRoles(ctx, userID)
	roleKeys := make([]string, 0, len(roles))
	for _, r := range roles {
		roleKeys = append(roleKeys, r.ID)
	}

	tok, err := SignAccessToken(userID, sessionID, roleKeys, expires)
	if err != nil {
		return gen.Session{}, fmt.Errorf("auth: sign client token: %w", err)
	}

	sess, err := q.CreateSession(ctx, gen.CreateSessionParams{
		ID:          sessionID,
		UserID:      userID,
		AccessToken: tok,
		ExpiresAt:   expires,
		CreatedAt:   now,
		LastActive:  now,
	})
	if err != nil {
		return gen.Session{}, fmt.Errorf("auth: create client session: %w", err)
	}
	return sess, nil
}
