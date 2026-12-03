package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
)

// AdminBootstrapOptions configures EnsureAdminUserWithOptions behavior beyond
// the env-var-driven defaults (solo auth mode needs both).
type AdminBootstrapOptions struct {
	// RequirePasswordChange, when true, marks a newly created admin user (and
	// a password reset) as needing a forced password change on next login.
	// Solo mode always sets this true for a generated password.
	RequirePasswordChange bool
	// BootstrapFilePath, if non-empty, writes the generated password to this
	// path (mode 0600) instead of printing it to w. Solo mode prefers a file
	// over an info-log line since a single operator can read it once
	// and the daemon's stdout is more likely to end up in shared logs.
	BootstrapFilePath string
}

// EnsureAdminUser creates or resets the admin user based on env vars, using
// team-mode defaults (RequirePasswordChange: false, password printed to w).
//
// KCADDY_ADMIN_PASSWORD — password to use at first creation (or on reset).
//
//	If unset on first creation, a random password is generated and printed to w.
//
// KCADDY_ADMIN_RESET — any truthy value (1/true/yes) forces password reset
//
//	and clears all enrolled 2FA devices for the admin user.
func EnsureAdminUser(ctx context.Context, db *DB, w io.Writer) error {
	return EnsureAdminUserWithOptions(ctx, db, w, AdminBootstrapOptions{})
}

// EnsureAdminUserWithOptions is EnsureAdminUser with solo-mode behavior
// : opts.RequirePasswordChange forces a password change on the
// generated password, and opts.BootstrapFilePath writes it to a 0600 file
// instead of stdout.
func EnsureAdminUserWithOptions(ctx context.Context, db *DB, w io.Writer, opts AdminBootstrapOptions) error {
	q := db.Q()
	const adminAlias = "admin"

	passwordEnv := os.Getenv("KCADDY_ADMIN_PASSWORD")
	resetRequested := isTruthy(os.Getenv("KCADDY_ADMIN_RESET"))

	existing, lookupErr := q.GetUserByAlias(ctx, adminAlias)
	userExists := lookupErr == nil
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		return fmt.Errorf("store: admin bootstrap lookup: %w", lookupErr)
	}

	if !userExists {
		password := passwordEnv
		var err error
		generated := password == ""
		if generated {
			password, err = generatePassword()
			if err != nil {
				return fmt.Errorf("store: admin bootstrap generate password: %w", err)
			}
		}
		hash, err := HashPassword(password)
		if err != nil {
			return fmt.Errorf("store: admin bootstrap hash: %w", err)
		}
		adminID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("store: admin bootstrap uuid: %w", err)
		}
		now := time.Now().UTC()
		requireChange := opts.RequirePasswordChange && generated
		user, err := q.CreateUser(ctx, gen.CreateUserParams{
			ID:                    adminID,
			Alias:                 adminAlias,
			PasswordHash:          hash,
			FirstName:             sql.NullString{String: "Admin", Valid: true},
			LastName:              sql.NullString{String: "User", Valid: true},
			AccountKind:           "normal",
			IsAdmin:               true,
			RequirePasswordChange: stypes.BoolInt(requireChange),
			CreatedAt:             now,
			UpdatedAt:             now,
		})
		if err != nil {
			return fmt.Errorf("store: admin bootstrap create: %w", err)
		}
		if err := q.UpsertUserRole(ctx, gen.UpsertUserRoleParams{
			UserID: user.ID,
			RoleID: "admin",
		}); err != nil {
			_, _ = fmt.Fprintf(w, "KCADDY WARN: admin role assignment failed: %v\n", err)
		}
		if generated {
			if err := deliverGeneratedPassword(w, opts.BootstrapFilePath, password); err != nil {
				return err
			}
		}
		return nil
	}

	if resetRequested {
		password := passwordEnv
		var err error
		generated := password == ""
		if generated {
			password, err = generatePassword()
			if err != nil {
				return fmt.Errorf("store: admin bootstrap generate reset password: %w", err)
			}
		}
		hash, err := HashPassword(password)
		if err != nil {
			return fmt.Errorf("store: admin bootstrap hash reset: %w", err)
		}
		now := time.Now().UTC()
		requireChange := opts.RequirePasswordChange && generated
		if err := q.AdminSetUserPasswordHash(ctx, gen.AdminSetUserPasswordHashParams{
			ID:                    existing.ID,
			PasswordHash:          hash,
			RequirePasswordChange: stypes.BoolInt(requireChange),
			UpdatedAt:             now,
		}); err != nil {
			return fmt.Errorf("store: admin bootstrap reset password: %w", err)
		}
		if err := q.UpdateUserAccountKind(ctx, gen.UpdateUserAccountKindParams{
			ID:          existing.ID,
			AccountKind: "normal",
			UpdatedAt:   now,
		}); err != nil {
			return fmt.Errorf("store: admin bootstrap reset account kind: %w", err)
		}
		if err := q.SoftDeleteAllUserDevices(ctx, gen.SoftDeleteAllUserDevicesParams{
			UserID:    existing.ID,
			DeletedAt: sql.NullTime{Time: now, Valid: true},
		}); err != nil {
			return fmt.Errorf("store: admin bootstrap clear devices: %w", err)
		}
		if generated {
			if err := deliverGeneratedPassword(w, opts.BootstrapFilePath, password); err != nil {
				return err
			}
		} else {
			_, _ = fmt.Fprintf(w, "KCADDY: admin password reset from KCADDY_ADMIN_PASSWORD. All 2FA devices removed.\n")
		}
	}

	return nil
}

// deliverGeneratedPassword writes a generated admin password to
// bootstrapFilePath (mode 0600) when set, else prints it to w. It never logs
// the password to both — a bootstrap file is the "read it once" path;
// stdout is the fallback for environments without a writable bootstrap dir.
func deliverGeneratedPassword(w io.Writer, bootstrapFilePath, password string) error {
	if bootstrapFilePath == "" {
		_, _ = fmt.Fprintf(w, "KCADDY: admin user created. Password: %s\n", password)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(bootstrapFilePath), 0o700); err != nil {
		return fmt.Errorf("store: admin bootstrap create dir: %w", err)
	}
	contents := fmt.Sprintf("username: admin\npassword: %s\n", password)
	if err := os.WriteFile(bootstrapFilePath, []byte(contents), 0o600); err != nil {
		return fmt.Errorf("store: admin bootstrap write file: %w", err)
	}
	_, _ = fmt.Fprintf(w, "KCADDY: admin user created. Password written to %s (mode 0600) — read once and delete.\n", bootstrapFilePath)
	return nil
}

func isTruthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func generatePassword() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
