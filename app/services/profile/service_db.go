package profile

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/3a9f6a8896/kcaddy2/app/services/sessionnotify"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// NewDBService returns a profile Service backed by PostgreSQL.
// n may be nil — WS broadcasts are skipped if no notifier is provided.
func NewDBService(db *store.DB, n port.Notifier) *Service {
	return &Service{db: db, notifier: n}
}

func (s *Service) dbGetProfile(username string, profileID openapi_types.UUID, isAdmin bool) api.Profile {
	ctx := context.Background()
	row, err := s.db.Q().GetProfileByAlias(ctx, username)
	if err != nil {
		return api.Profile{Id: profileID, Alias: username, Roles: profileRolesFallback(isAdmin)}
	}
	p := profileRowToAPI(row)
	roles, err := s.db.Q().GetUserRoles(ctx, row.ID)
	if err != nil || len(roles) == 0 {
		p.Roles = profileRolesFallback(bool(row.IsAdmin))
	} else {
		p.Roles = profileRolesToAPI(roles)
	}
	return p
}

func (s *Service) dbUpdateProfile(username string, profileID openapi_types.UUID, isAdmin bool, patch api.ProfileUpdate) api.Profile {
	ctx := context.Background()

	// Build COALESCE params: pass existing value for unset fields to preserve them.
	// sqlc generates plain string for $2 (alias), so we pass the existing alias when not patched.
	newAlias := username
	if patch.Alias != nil {
		newAlias = *patch.Alias
	}

	var firstName, lastName, email, photoURL sql.NullString
	if patch.FirstName != nil {
		firstName = sql.NullString{String: *patch.FirstName, Valid: true}
	}
	if patch.LastName != nil {
		lastName = sql.NullString{String: *patch.LastName, Valid: true}
	}
	if patch.Email != nil {
		email = sql.NullString{String: string(*patch.Email), Valid: true}
	}
	if patch.PhotoUrl != nil {
		photoURL = sql.NullString{String: *patch.PhotoUrl, Valid: true}
	}

	var changedFields []string
	if patch.Alias != nil {
		changedFields = append(changedFields, "alias")
	}
	if patch.FirstName != nil {
		changedFields = append(changedFields, "first_name")
	}
	if patch.LastName != nil {
		changedFields = append(changedFields, "last_name")
	}
	if patch.Email != nil {
		changedFields = append(changedFields, "email")
	}
	if patch.PhotoUrl != nil {
		changedFields = append(changedFields, "photo_url")
	}

	row, err := s.db.Q().UpdateProfileFields(ctx, gen.UpdateProfileFieldsParams{
		Alias:     username,
		Alias_2:   newAlias,
		FirstName: firstName,
		LastName:  lastName,
		Email:     email,
		PhotoUrl:  photoURL,
		UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		return api.Profile{Id: profileID, Alias: username, Roles: profileRolesFallback(isAdmin)}
	}
	audit.ProfileUpdate(ctx, row.ID.String(), changedFields)
	p := profileUpdateRowToAPI(row)
	roles, err := s.db.Q().GetUserRoles(ctx, row.ID)
	if err != nil || len(roles) == 0 {
		p.Roles = profileRolesFallback(bool(row.IsAdmin))
	} else {
		p.Roles = profileRolesToAPI(roles)
	}
	return p
}

func (s *Service) dbChangePassword(username, currentAccessToken string, req api.ChangePasswordRequest) (api.PasswordChangeResult, error) {
	ctx := context.Background()
	q := s.db.Q()

	hashVal, err := q.GetPasswordHashByAlias(ctx, username)
	if err != nil {
		return api.PasswordChangeResult{}, ErrInvalidCurrentPassword
	}

	if err := store.VerifyPassword(req.CurrentPassword, hashVal); err != nil {
		return api.PasswordChangeResult{}, ErrInvalidCurrentPassword
	}
	if len(req.NewPassword) < 8 {
		return api.PasswordChangeResult{}, ErrPasswordPolicy
	}
	if req.NewPassword == "frozen" {
		return api.PasswordChangeResult{}, ErrPasswordFrozen
	}

	newHash, err := store.HashPassword(req.NewPassword)
	if err != nil {
		return api.PasswordChangeResult{}, fmt.Errorf("profile: hash password: %w", err)
	}
	_ = q.UpdatePasswordHashByAlias(ctx, gen.UpdatePasswordHashByAliasParams{
		Alias:        username,
		PasswordHash: newHash,
		UpdatedAt:    time.Now().UTC(),
	})

	tokens, _ := q.ListSessionAccessTokensExcept(ctx, gen.ListSessionAccessTokensExceptParams{
		Alias:       username,
		AccessToken: currentAccessToken,
	})
	_ = q.DeleteNonCurrentSessionsByAlias(ctx, gen.DeleteNonCurrentSessionsByAliasParams{
		Alias:       username,
		AccessToken: currentAccessToken,
	})
	sessionnotify.RevokeSessionsAndNotify(s.notifier, tokens...)
	audit.ProfilePasswordChange(ctx, username)

	currentRevoked := false
	return api.PasswordChangeResult{
		SessionsRevoked:       int32(len(tokens)),
		CurrentSessionRevoked: &currentRevoked,
	}, nil
}

func (s *Service) dbEnrollTotp(username string) api.TotpEnrollment {
	ctx := context.Background()
	q := s.db.Q()

	// Never rotate a pending enrollment: duplicate enroll calls (Strict Mode,
	// remounts, tab churn) must return the same secret the user already scanned.
	if existing, err := q.GetActiveTotpEnrollmentByAlias(ctx, gen.GetActiveTotpEnrollmentByAliasParams{Alias: username, Now: time.Now()}); err == nil {
		if enrollment := totpEnrollmentFromStored(username, existing.ID, existing.Secret); enrollment.EnrollmentId != (openapi_types.UUID{}) {
			return enrollment
		}
	}

	key, err := auth.GenerateTOTPForUser(username)
	if err != nil {
		return api.TotpEnrollment{}
	}

	_ = q.DeleteTotpEnrollmentsByAlias(ctx, username)

	enrollID := genUUID()
	enrollNow := time.Now().UTC()
	if _, err := q.CreateTotpEnrollment(ctx, gen.CreateTotpEnrollmentParams{
		ID:        enrollID,
		Secret:    key.Secret(),
		Alias:     username,
		CreatedAt: enrollNow,
		ExpiresAt: enrollNow.Add(30 * time.Minute),
	}); err != nil {
		return api.TotpEnrollment{}
	}

	return api.TotpEnrollment{
		EnrollmentId: openapi_types.UUID(enrollID),
		OtpauthUri:   key.URL(),
		Secret:       key.Secret(),
	}
}

func totpEnrollmentFromStored(username string, enrollID uuid.UUID, secret string) api.TotpEnrollment {
	key, err := auth.TOTPKeyFromSecret(username, secret)
	if err != nil {
		return api.TotpEnrollment{}
	}
	return api.TotpEnrollment{
		EnrollmentId: openapi_types.UUID(enrollID),
		OtpauthUri:   key.URL(),
		Secret:       secret,
	}
}

func (s *Service) dbConfirmTotp(username string, req api.TotpConfirmRequest) (api.TwoFactorDevice, error) {
	ctx := context.Background()
	q := s.db.Q()

	enrollID := uuid.UUID(req.EnrollmentId)
	enroll, err := q.GetTotpEnrollmentByID(ctx, gen.GetTotpEnrollmentByIDParams{
		ID:    enrollID,
		Alias: username,
		Now:   time.Now(),
	})
	if err != nil {
		return api.TwoFactorDevice{}, ErrEnrollmentNotFound
	}
	if !auth.ValidateTOTPForAccount(username, enroll.Secret, req.Code) {
		return api.TwoFactorDevice{}, ErrInvalidTotpCode
	}
	_ = q.DeleteTotpEnrollment(ctx, enrollID)

	enc, err := auth.EncryptSecret(enroll.Secret)
	if err != nil {
		return api.TwoFactorDevice{}, fmt.Errorf("profile: encrypt totp: %w", err)
	}
	blob, _ := json.Marshal(map[string]string{"secret_enc": enc})

	label := "Authenticator app"
	deviceID := genUUID()
	row, err := q.CreateTwoFactorDevice(ctx, gen.CreateTwoFactorDeviceParams{
		Alias:     username,
		Kind:      "totp",
		Label:     sql.NullString{String: label, Valid: true},
		Blob:      stypes.NullRawJSON{RawMessage: blob, Valid: true},
		ID:        deviceID,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return api.TwoFactorDevice{}, fmt.Errorf("profile: create device: %w", err)
	}
	audit.Auth2FADeviceEnroll(ctx, "totp", label)
	upgradeToSecondFactor(ctx, q, username)
	return createDeviceRowToAPI(row), nil
}

func (s *Service) dbFinishPasskeyRegistration(username string, req api.PasskeyRegistrationResult) (api.TwoFactorDevice, error) {
	ctx := context.Background()
	row, err := s.db.Q().GetProfileByAlias(ctx, username)
	if err != nil {
		return api.TwoFactorDevice{}, ErrDeviceNotFound
	}
	label := "Passkey device"
	if req.Label != nil {
		label = *req.Label
	}
	credential := req.Credential
	if credential == nil {
		return api.TwoFactorDevice{}, fmt.Errorf("profile: missing passkey credential")
	}
	if err := auth.FinishPasskeyRegistration(ctx, s.db.Q(), row.ID, username, uuid.UUID(req.RegistrationId), credential); err != nil {
		return api.TwoFactorDevice{}, fmt.Errorf("profile: finish passkey: %w", err)
	}
	blob, _ := json.Marshal(map[string]string{"credential_id": "registered"})
	deviceRow, err := s.db.Q().CreateTwoFactorDevice(ctx, gen.CreateTwoFactorDeviceParams{
		Alias: username,
		Kind:  "passkey",
		Label: sql.NullString{String: label, Valid: true},
		Blob:  stypes.NullRawJSON{RawMessage: blob, Valid: true},
	})
	if err != nil {
		return api.TwoFactorDevice{}, fmt.Errorf("profile: create passkey: %w", err)
	}
	audit.Auth2FADeviceEnroll(ctx, "passkey", label)
	upgradeToSecondFactor(ctx, s.db.Q(), username)
	return createDeviceRowToAPI(deviceRow), nil
}

func (s *Service) dbBeginPasskeyRegistration(username string) api.PasskeyRegistrationOptions {
	ctx := context.Background()
	row, err := s.db.Q().GetProfileByAlias(ctx, username)
	if err != nil {
		return api.PasskeyRegistrationOptions{RegistrationId: newUUID()}
	}
	publicKey, sessionID, err := auth.BeginPasskeyRegistration(ctx, s.db.Q(), row.ID, username)
	if err != nil {
		return api.PasskeyRegistrationOptions{RegistrationId: newUUID()}
	}
	return api.PasskeyRegistrationOptions{
		RegistrationId: openapi_types.UUID(sessionID),
		PublicKey:      publicKey,
	}
}

func (s *Service) dbListTwoFactorDevices(username string) api.TwoFactorDeviceList {
	ctx := context.Background()
	rows, err := s.db.Q().ListProfileTwoFactorDevices(ctx, username)
	if err != nil || len(rows) == 0 {
		return api.TwoFactorDeviceList{Data: []api.TwoFactorDevice{}, NextCursor: nil}
	}
	devices := make([]api.TwoFactorDevice, 0, len(rows))
	for _, r := range rows {
		apiID := openapi_types.UUID(r.ID)
		d := api.TwoFactorDevice{
			Id:        apiID,
			Kind:      api.TwoFactorDeviceKind(r.Kind),
			CreatedAt: r.CreatedAt,
		}
		if r.Label.Valid {
			d.Label = &r.Label.String
		}
		devices = append(devices, d)
	}
	return api.TwoFactorDeviceList{Data: devices, NextCursor: nil}
}

func (s *Service) dbDeleteTwoFactorDevice(username string, deviceID openapi_types.UUID) error {
	ctx := context.Background()
	err := s.db.Q().DeleteProfileDevice(ctx, gen.DeleteProfileDeviceParams{
		ID:    uuid.UUID(deviceID),
		Alias: username,
	})
	if err != nil {
		return ErrDeviceNotFound
	}
	audit.Auth2FADeviceDelete(ctx, deviceID.String(), "")
	downgradeIfNoDevices(ctx, s.db.Q(), username)
	return nil
}

func (s *Service) dbListSessions(username, currentAccessToken string) api.SessionList {
	ctx := context.Background()
	rows, _ := s.db.Q().ListSessionsByAlias(ctx, username)
	sessions := make([]api.Session, 0, len(rows))
	for _, r := range rows {
		apiID := openapi_types.UUID(r.ID)
		sessions = append(sessions, api.Session{
			Id:           apiID,
			AccessToken:  r.AccessToken,
			TokenType:    api.Bearer,
			ExpiresAt:    r.ExpiresAt,
			IsCurrent:    r.AccessToken == currentAccessToken,
			CreatedAt:    &r.CreatedAt,
			LastActiveAt: &r.LastActive,
		})
	}
	return api.SessionList{Data: sessions, NextCursor: nil}
}

func (s *Service) dbRevokeSessions(username, currentAccessToken string, scope api.BulkSessionRevokeRequestScope) api.SessionRevokeResult {
	ctx := context.Background()
	q := s.db.Q()

	if scope == api.AllExceptCurrent {
		tokens, _ := q.ListSessionAccessTokensExcept(ctx, gen.ListSessionAccessTokensExceptParams{
			Alias:       username,
			AccessToken: currentAccessToken,
		})
		_ = q.DeleteNonCurrentSessionsByAlias(ctx, gen.DeleteNonCurrentSessionsByAliasParams{
			Alias:       username,
			AccessToken: currentAccessToken,
		})
		sessionnotify.RevokeSessionsAndNotify(s.notifier, tokens...)
		return api.SessionRevokeResult{
			RevokedCount:          int32(len(tokens)),
			CurrentSessionRevoked: false,
		}
	}

	tokens, _ := q.ListSessionAccessTokensByAlias(ctx, username)
	_ = q.DeleteAllSessionsByAlias(ctx, username)
	sessionnotify.RevokeSessionsAndNotify(s.notifier, tokens...)
	return api.SessionRevokeResult{
		RevokedCount:          int32(len(tokens)),
		CurrentSessionRevoked: true,
	}
}

func (s *Service) dbRevokeSession(username, currentAccessToken string, sessionID openapi_types.UUID) error {
	ctx := context.Background()
	q := s.db.Q()

	token, err := q.GetSessionAccessTokenByIDAndAlias(ctx, gen.GetSessionAccessTokenByIDAndAliasParams{
		ID:    uuid.UUID(sessionID),
		Alias: username,
	})
	if err != nil {
		return ErrSessionNotFound
	}
	if err := q.DeleteSessionByIDAndAlias(ctx, gen.DeleteSessionByIDAndAliasParams{
		ID:    uuid.UUID(sessionID),
		Alias: username,
	}); err != nil {
		return ErrSessionNotFound
	}
	if token != currentAccessToken {
		sessionnotify.RevokeSessionsAndNotify(s.notifier, token)
	}
	return nil
}

func (s *Service) dbListEngagements(username string) api.ProfileEngagementList {
	ctx := context.Background()
	rows, err := s.db.Q().ListProfileEngagements(ctx, username)
	if err != nil {
		return api.ProfileEngagementList{Data: []api.ProfileEngagementItem{}, NextCursor: nil}
	}
	items := make([]api.ProfileEngagementItem, 0, len(rows))
	for _, r := range rows {
		apiID := openapi_types.UUID(r.ID)
		items = append(items, api.ProfileEngagementItem{
			Id:             apiID,
			Name:           r.Name,
			Alias:          r.Alias,
			Active:         bool(r.Active),
			EngagementRole: api.RoleKey(r.EngagementRole),
		})
	}
	return api.ProfileEngagementList{Data: items, NextCursor: nil}
}

func profileRolesFallback(isAdmin bool) []api.Role {
	if isAdmin {
		return []api.Role{{Id: "admin", Name: "Administrator"}}
	}
	return []api.Role{{Id: "user", Name: "User"}}
}

func profileRolesToAPI(rows []gen.Role) []api.Role {
	out := make([]api.Role, 0, len(rows))
	for _, r := range rows {
		role := api.Role{Id: api.RoleKey(r.ID), Name: r.Name}
		if r.Description.Valid {
			role.Description = &r.Description.String
		}
		out = append(out, role)
	}
	return out
}

func profileRowToAPI(row gen.GetProfileByAliasRow) api.Profile {
	p := api.Profile{
		Id:    openapi_types.UUID(row.ID),
		Alias: row.Alias,
	}
	if row.FirstName.Valid {
		p.FirstName = &row.FirstName.String
	}
	if row.LastName.Valid {
		p.LastName = &row.LastName.String
	}
	if row.Email.Valid {
		e := openapi_types.Email(row.Email.String)
		p.Email = &e
	}
	if row.PhotoUrl.Valid {
		p.PhotoUrl = &row.PhotoUrl.String
	}
	return p
}

func profileUpdateRowToAPI(row gen.UpdateProfileFieldsRow) api.Profile {
	p := api.Profile{
		Id:    openapi_types.UUID(row.ID),
		Alias: row.Alias,
	}
	if row.FirstName.Valid {
		p.FirstName = &row.FirstName.String
	}
	if row.LastName.Valid {
		p.LastName = &row.LastName.String
	}
	if row.Email.Valid {
		e := openapi_types.Email(row.Email.String)
		p.Email = &e
	}
	if row.PhotoUrl.Valid {
		p.PhotoUrl = &row.PhotoUrl.String
	}
	return p
}

func createDeviceRowToAPI(row gen.CreateTwoFactorDeviceRow) api.TwoFactorDevice {
	d := api.TwoFactorDevice{
		Id:        openapi_types.UUID(row.ID),
		Kind:      api.TwoFactorDeviceKind(row.Kind),
		CreatedAt: row.CreatedAt,
	}
	if row.Label.Valid {
		d.Label = &row.Label.String
	}
	return d
}

func genUUID() uuid.UUID {
	id, err := uuid.NewRandom()
	if err != nil {
		panic(fmt.Sprintf("profile db: uuid: %v", err))
	}
	return id
}

// upgradeToSecondFactor sets account_kind = 'second_factor' when the user's current kind
// is 'normal'. Called after a 2FA device is successfully enrolled. Does not override
// 'forced_reset' so that a forced-reset user still sees the reset flow at next login.
func upgradeToSecondFactor(ctx context.Context, q gen.Querier, username string) {
	user, err := q.GetUserByAlias(ctx, username)
	if err != nil || user.AccountKind != "normal" {
		return
	}
	_ = q.UpdateUserAccountKind(ctx, gen.UpdateUserAccountKindParams{
		ID:          user.ID,
		AccountKind: "second_factor",
		UpdatedAt:   time.Now().UTC(),
	})
}

// downgradeIfNoDevices sets account_kind back to 'normal' (or 'forced_reset' if
// require_password_change is still set) when the user has no remaining 2FA devices.
// Called after a 2FA device is deleted.
func downgradeIfNoDevices(ctx context.Context, q gen.Querier, username string) {
	user, err := q.GetUserByAlias(ctx, username)
	if err != nil {
		return
	}
	count, err := q.CountUserDevices(ctx, user.ID)
	if err != nil || count > 0 {
		return
	}
	kind := "normal"
	if bool(user.RequirePasswordChange) {
		kind = "forced_reset"
	}
	_ = q.UpdateUserAccountKind(ctx, gen.UpdateUserAccountKindParams{
		ID:          user.ID,
		AccountKind: kind,
		UpdatedAt:   time.Now().UTC(),
	})
}
