package auth

import (
	"context"
	"database/sql"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

const (
	authLockoutThreshold = int32(5)
	authLockoutMinutes   = int32(15)
)

func (s *Service) dbAuthFailure(ctx context.Context, q gen.Querier, userID uuid.UUID) error {
	now := time.Now()
	lockedUntil := now.Add(time.Duration(authLockoutMinutes) * time.Minute)
	row, err := q.IncrementUserFailedAttempts(ctx, gen.IncrementUserFailedAttemptsParams{
		ID:               userID,
		FailedAttempts:   authLockoutThreshold,
		LockedUntilValue: sql.NullTime{Time: lockedUntil, Valid: true},
		UpdatedAt:        now,
	})
	if err != nil {
		return ErrInvalidCredentials
	}
	if row.LockedUntil.Valid && row.LockedUntil.Time.After(now) {
		return ErrAccountLocked
	}
	return ErrInvalidCredentials
}

func (s *Service) dbResetAuthFailures(ctx context.Context, q gen.Querier, userID uuid.UUID) {
	_ = q.ResetUserFailedAttempts(ctx, gen.ResetUserFailedAttemptsParams{
		ID:        userID,
		UpdatedAt: time.Now(),
	})
}
