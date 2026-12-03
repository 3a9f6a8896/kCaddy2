package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
)

type devAccount struct {
	alias       string
	accountKind string
	isAdmin     bool
	roles       []string
}

var devAccounts = []devAccount{
	{alias: "admin", accountKind: "normal", isAdmin: true, roles: []string{"admin"}},
	{alias: "locked", accountKind: "locked", isAdmin: true, roles: []string{"admin"}},
	{alias: "2fa", accountKind: "second_factor", isAdmin: true, roles: []string{"admin"}},
	{alias: "reset", accountKind: "forced_reset", isAdmin: true, roles: []string{"admin"}},
	{alias: "analyst", accountKind: "normal", isAdmin: false, roles: []string{"user"}},
	{alias: "reader-one", accountKind: "normal", isAdmin: false, roles: []string{"reader"}},
	{alias: "operator", accountKind: "normal", isAdmin: true, roles: []string{"user"}},
	{alias: "auditor", accountKind: "normal", isAdmin: true, roles: []string{"reader"}},
}

// SeedDevAccounts inserts MSW-aligned dev users when missing (idempotent).
func SeedDevAccounts(ctx context.Context, db *DB) error {
	hash, err := HashPassword("password")
	if err != nil {
		return fmt.Errorf("store: seed hash password: %w", err)
	}

	q := db.Q()
	for _, acct := range devAccounts {
		if _, err := q.GetUserByAlias(ctx, acct.alias); err == nil {
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: seed lookup %q: %w", acct.alias, err)
		}

		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("store: seed uuid %q: %w", acct.alias, err)
		}
		now := time.Now().UTC()
		user, err := q.CreateUser(ctx, gen.CreateUserParams{
			ID:                    id,
			Alias:                 acct.alias,
			PasswordHash:          hash,
			FirstName:             sql.NullString{String: acct.alias, Valid: true},
			LastName:              sql.NullString{String: "user", Valid: true},
			Email:                 sql.NullString{String: acct.alias + "@example.com", Valid: true},
			AccountKind:           acct.accountKind,
			IsAdmin:               stypes.BoolInt(acct.isAdmin),
			RequirePasswordChange: stypes.BoolInt(acct.accountKind == "forced_reset"),
			CreatedAt:             now,
			UpdatedAt:             now,
		})
		if err != nil {
			return fmt.Errorf("store: seed create %q: %w", acct.alias, err)
		}

		for _, roleID := range acct.roles {
			if err := q.UpsertUserRole(ctx, gen.UpsertUserRoleParams{
				UserID: user.ID,
				RoleID: roleID,
			}); err != nil {
				return fmt.Errorf("store: seed role %q: %w", roleID, err)
			}
		}
	}
	return nil
}
