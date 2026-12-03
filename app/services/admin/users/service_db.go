package users

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/sessionnotify"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// NewDBService returns an admin users Service backed by the unified users table.
// n may be nil — WS broadcasts are skipped if no notifier is provided.
func NewDBService(db *store.DB, n port.Notifier) *Service {
	return &Service{db: db, notifier: n}
}

func (s *Service) dbListUsers() api.UserList {
	ctx := context.Background()
	rows, err := s.db.Q().ListUsers(ctx)
	if err != nil {
		return api.UserList{Data: []api.User{}, NextCursor: nil}
	}
	out := make([]api.User, 0, len(rows))
	for _, r := range rows {
		roles, _ := s.db.Q().GetUserRoles(ctx, r.ID)
		out = append(out, adminUserRowToAPI(r, roles))
	}
	return api.UserList{Data: out, NextCursor: nil}
}

func (s *Service) dbCreateUser(req api.UserCreate) (api.User, error) {
	ctx := context.Background()
	q := s.db.Q()

	var pw string
	if req.Password == "" {
		pw = "password"
	} else {
		pw = req.Password
	}
	hash, err := store.HashPassword(pw)
	if err != nil {
		return api.User{}, fmt.Errorf("users: hash password: %w", err)
	}

	var requireReset bool
	if req.RequirePasswordChange != nil {
		requireReset = *req.RequirePasswordChange
	}

	var firstName, lastName sql.NullString
	if req.FirstName != nil {
		firstName = sql.NullString{String: *req.FirstName, Valid: true}
	}
	if req.LastName != nil {
		lastName = sql.NullString{String: *req.LastName, Valid: true}
	}
	var emailStr sql.NullString
	if req.Email != nil {
		emailStr = sql.NullString{String: string(*req.Email), Valid: true}
	}

	userID, err := uuid.NewV7()
	if err != nil {
		return api.User{}, fmt.Errorf("users: new uuid: %w", err)
	}
	userNow := time.Now().UTC()
	accountKind := "normal"
	row, err := q.AdminCreateUser(ctx, gen.AdminCreateUserParams{
		ID:                    userID,
		Alias:                 req.Alias,
		PasswordHash:          hash,
		FirstName:             firstName,
		LastName:              lastName,
		Email:                 emailStr,
		RequirePasswordChange: stypes.BoolInt(requireReset),
		AccountKind:           accountKind,
		CreatedAt:             userNow,
		UpdatedAt:             userNow,
	})
	if err != nil {
		return api.User{}, fmt.Errorf("users: create: %w", err)
	}

	// Assign roles.
	if req.RoleKeys != nil {
		for _, roleKey := range *req.RoleKeys {
			_ = q.UpsertUserRole(ctx, gen.UpsertUserRoleParams{
				UserID: row.ID,
				RoleID: string(roleKey),
			})
		}
	} else {
		_ = q.UpsertUserRole(ctx, gen.UpsertUserRoleParams{UserID: row.ID, RoleID: "user"})
	}

	roles, _ := q.GetUserRoles(ctx, row.ID)
	emailVal := ""
	if emailStr.Valid {
		emailVal = emailStr.String
	}
	audit.AdminUserCreate(ctx, row.Alias, emailVal, bool(row.IsAdmin))
	if s.notifier != nil {
		s.notifier.BroadcastRowAppend("admin/users", row.ID.String())
	}
	return adminCreateRowToAPI(row, roles), nil
}

func (s *Service) dbGetUser(userID openapi_types.UUID) (api.User, error) {
	ctx := context.Background()
	q := s.db.Q()
	id := uuid.UUID(userID)
	row, err := q.AdminGetUser(ctx, id)
	if err != nil {
		return api.User{}, ErrUserNotFound
	}
	roles, _ := q.GetUserRoles(ctx, id)
	return adminGetRowToAPI(row, roles), nil
}

func (s *Service) dbUpdateUser(userID openapi_types.UUID, req api.UserUpdate) (api.User, error) {
	ctx := context.Background()
	q := s.db.Q()
	id := uuid.UUID(userID)

	// Fetch current to use existing values for unchanged COALESCE params.
	current, err := q.AdminGetUser(ctx, id)
	if err != nil {
		return api.User{}, ErrUserNotFound
	}

	newAlias := current.Alias
	if req.Alias != nil {
		newAlias = *req.Alias
	}
	var firstName, lastName, email, photoURL sql.NullString
	if req.FirstName != nil {
		firstName = sql.NullString{String: *req.FirstName, Valid: true}
	} else if current.FirstName.Valid {
		firstName = current.FirstName
	}
	if req.LastName != nil {
		lastName = sql.NullString{String: *req.LastName, Valid: true}
	} else if current.LastName.Valid {
		lastName = current.LastName
	}
	if req.Email != nil {
		email = sql.NullString{String: string(*req.Email), Valid: true}
	} else if current.Email.Valid {
		email = current.Email
	}
	if req.PhotoUrl != nil {
		photoURL = sql.NullString{String: *req.PhotoUrl, Valid: true}
	} else if current.PhotoUrl.Valid {
		photoURL = current.PhotoUrl
	}

	row, err := q.AdminUpdateUser(ctx, gen.AdminUpdateUserParams{
		ID:        id,
		Alias:     newAlias,
		FirstName: firstName,
		LastName:  lastName,
		Email:     email,
		PhotoUrl:  photoURL,
		UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		return api.User{}, ErrUserNotFound
	}

	if req.RoleKeys != nil {
		_ = q.DeleteUserRole(ctx, id)
		for _, roleKey := range *req.RoleKeys {
			_ = q.UpsertUserRole(ctx, gen.UpsertUserRoleParams{UserID: id, RoleID: string(roleKey)})
		}
	}

	roles, _ := q.GetUserRoles(ctx, id)
	audit.AdminUsersUpdate(ctx, userID.String(), row.Alias)
	if s.notifier != nil {
		s.notifier.BroadcastRecordPatch("admin/users", userID.String())
	}
	return adminUpdateRowToAPI(row, roles), nil
}

func (s *Service) dbDeleteUser(userID openapi_types.UUID) error {
	ctx := context.Background()
	id := uuid.UUID(userID)
	var alias string
	if row, err := s.db.Q().AdminGetUser(ctx, id); err == nil {
		alias = row.Alias
	}
	delNow := time.Now().UTC()
	if err := s.db.Q().AdminSoftDeleteUser(ctx, gen.AdminSoftDeleteUserParams{
		ID:        id,
		DeletedAt: sql.NullTime{Time: delNow, Valid: true},
		UpdatedAt: delNow,
	}); err != nil {
		return err
	}
	audit.AdminUserDelete(ctx, userID.String(), alias)
	if s.notifier != nil {
		s.notifier.BroadcastRowRemove("admin/users", userID.String())
	}
	return nil
}

func (s *Service) dbDeleteUsers(req api.BulkIdRequest) api.BulkDeleteResult {
	ctx := context.Background()
	var deleted int32
	bulkDelNow := time.Now().UTC()
	for _, id := range req.Ids {
		err := s.db.Q().AdminSoftDeleteUser(ctx, gen.AdminSoftDeleteUserParams{
			ID:        uuid.UUID(id),
			DeletedAt: sql.NullTime{Time: bulkDelNow, Valid: true},
			UpdatedAt: bulkDelNow,
		})
		if err == nil {
			deleted++
		}
	}
	return api.BulkDeleteResult{DeletedCount: deleted}
}

func (s *Service) dbSetUserPassword(userID openapi_types.UUID, req api.AdminSetPasswordRequest) (api.PasswordChangeResult, error) {
	ctx := context.Background()
	q := s.db.Q()
	id := uuid.UUID(userID)

	userRow, err := q.AdminGetUser(ctx, id)
	if err != nil {
		return api.PasswordChangeResult{}, ErrUserNotFound
	}
	alias := userRow.Alias

	hash, err := store.HashPassword(req.NewPassword)
	if err != nil {
		return api.PasswordChangeResult{}, fmt.Errorf("users: hash password: %w", err)
	}

	var requireReset bool
	if req.RequirePasswordChange != nil {
		requireReset = *req.RequirePasswordChange
	}
	_ = q.AdminSetUserPasswordHash(ctx, gen.AdminSetUserPasswordHashParams{
		ID:                    id,
		PasswordHash:          hash,
		RequirePasswordChange: stypes.BoolInt(requireReset),
		UpdatedAt:             time.Now().UTC(),
	})

	audit.AdminUserPasswordSet(ctx, userID.String(), alias)
	sessions, _ := q.ListUserSessionAccessTokens(ctx, id)
	tokens := append(make([]string, 0, len(sessions)), sessions...)
	revoked := int32(len(tokens))
	_ = q.RevokeAllUserSessions(ctx, id)
	sessionnotify.RevokeSessionsAndNotify(s.notifier, tokens...)
	current := false
	return api.PasswordChangeResult{
		SessionsRevoked:       revoked,
		CurrentSessionRevoked: &current,
	}, nil
}

func (s *Service) dbListUserSessions(userID openapi_types.UUID) (api.SessionList, error) {
	ctx := context.Background()
	id := uuid.UUID(userID)
	if _, err := s.db.Q().AdminGetUser(ctx, id); err != nil {
		return api.SessionList{}, ErrUserNotFound
	}
	rows, _ := s.db.Q().ListUserSessions(ctx, id)
	out := make([]api.Session, 0, len(rows))
	for _, r := range rows {
		apiID := openapi_types.UUID(r.ID)
		out = append(out, api.Session{
			Id:           apiID,
			AccessToken:  r.AccessToken,
			TokenType:    api.Bearer,
			ExpiresAt:    r.ExpiresAt,
			IsCurrent:    false,
			CreatedAt:    &r.CreatedAt,
			LastActiveAt: &r.LastActive,
		})
	}
	return api.SessionList{Data: out, NextCursor: nil}, nil
}

func (s *Service) dbRevokeUserSessions(userID openapi_types.UUID) (api.SessionRevokeResult, error) {
	ctx := context.Background()
	id := uuid.UUID(userID)
	if _, err := s.db.Q().AdminGetUser(ctx, id); err != nil {
		return api.SessionRevokeResult{}, ErrUserNotFound
	}
	sessions, _ := s.db.Q().ListUserSessionAccessTokens(ctx, id)
	tokens := append(make([]string, 0, len(sessions)), sessions...)
	revoked := int32(len(tokens))
	_ = s.db.Q().RevokeAllUserSessions(ctx, id)
	sessionnotify.RevokeSessionsAndNotify(s.notifier, tokens...)
	return api.SessionRevokeResult{RevokedCount: revoked, CurrentSessionRevoked: false}, nil
}

func (s *Service) dbRevokeUserSession(userID, sessionID openapi_types.UUID) error {
	ctx := context.Background()
	q := s.db.Q()
	uid := uuid.UUID(userID)
	sid := uuid.UUID(sessionID)
	if _, err := q.AdminGetUser(ctx, uid); err != nil {
		return ErrUserNotFound
	}
	token, err := s.db.Q().GetUserSessionAccessTokenByID(ctx, gen.GetUserSessionAccessTokenByIDParams{
		ID:     sid,
		UserID: uid,
	})
	if err != nil {
		return ErrUserNotFound
	}
	if err := q.DeleteUserSession(ctx, gen.DeleteUserSessionParams{ID: sid, UserID: uid}); err != nil {
		return ErrUserNotFound
	}
	sessionnotify.RevokeSessionsAndNotify(s.notifier, token)
	return nil
}

func (s *Service) dbListUserTwoFactorDevices(userID openapi_types.UUID) (api.TwoFactorDeviceList, error) {
	ctx := context.Background()
	id := uuid.UUID(userID)
	if _, err := s.db.Q().AdminGetUser(ctx, id); err != nil {
		return api.TwoFactorDeviceList{}, ErrUserNotFound
	}
	rows, _ := s.db.Q().ListUserTwoFactorDevices(ctx, id)
	out := make([]api.TwoFactorDevice, 0, len(rows))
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
		out = append(out, d)
	}
	return api.TwoFactorDeviceList{Data: out, NextCursor: nil}, nil
}

func (s *Service) dbDeleteUserDevice(userID, deviceID openapi_types.UUID) error {
	ctx := context.Background()
	uid := uuid.UUID(userID)
	did := uuid.UUID(deviceID)
	if _, err := s.db.Q().AdminGetUser(ctx, uid); err != nil {
		return ErrUserNotFound
	}
	if err := s.db.Q().SoftDeleteUserDevice(ctx, gen.SoftDeleteUserDeviceParams{ID: did, UserID: uid, DeletedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true}}); err != nil {
		return ErrUserDeviceNotFound
	}
	// Mirror profile path: downgrade account_kind when last device is removed.
	if count, err := s.db.Q().CountUserDevices(ctx, uid); err == nil && count == 0 {
		if user, err := s.db.Q().GetUserByID(ctx, uid); err == nil {
			kind := "normal"
			if bool(user.RequirePasswordChange) {
				kind = "forced_reset"
			}
			_ = s.db.Q().UpdateUserAccountKind(ctx, gen.UpdateUserAccountKindParams{
				ID:          uid,
				AccountKind: kind,
				UpdatedAt:   time.Now().UTC(),
			})
		}
	}
	return nil
}

func (s *Service) dbListRoles() api.RoleList {
	ctx := context.Background()
	rows, _ := s.db.Q().ListRoles(ctx)
	out := make([]api.Role, 0, len(rows))
	for _, r := range rows {
		role := api.Role{Id: api.RoleKey(r.ID), Name: r.Name}
		if r.Description.Valid {
			role.Description = &r.Description.String
		}
		out = append(out, role)
	}
	return api.RoleList{Data: out, NextCursor: nil}
}

func (s *Service) dbListRoleUsers(roleID api.RoleKey) (api.UserList, error) {
	ctx := context.Background()
	rows, err := s.db.Q().ListUsersByRole(ctx, string(roleID))
	if err != nil || len(rows) == 0 {
		// check if role exists
		allRoles, _ := s.db.Q().ListRoles(ctx)
		found := false
		for _, r := range allRoles {
			if r.ID == string(roleID) {
				found = true
				break
			}
		}
		if !found {
			return api.UserList{}, ErrRoleNotFound
		}
		return api.UserList{Data: []api.User{}, NextCursor: nil}, nil
	}
	out := make([]api.User, 0, len(rows))
	for _, r := range rows {
		roles, _ := s.db.Q().GetUserRoles(ctx, r.ID)
		out = append(out, listUsersByRoleRowToAPI(r, roles))
	}
	return api.UserList{Data: out, NextCursor: nil}, nil
}

func (s *Service) dbAssignUsersToRole(roleID api.RoleKey, req api.RoleAssignmentRequest) (api.RoleAssignmentResult, error) {
	ctx := context.Background()
	q := s.db.Q()

	allRoles, _ := q.ListRoles(ctx)
	found := false
	for _, r := range allRoles {
		if r.ID == string(roleID) {
			found = true
			break
		}
	}
	if !found {
		return api.RoleAssignmentResult{}, ErrRoleNotFound
	}

	var assigned int32
	for _, userID := range req.UserIds {
		uid := uuid.UUID(userID)
		if _, err := q.AdminGetUser(ctx, uid); err != nil {
			continue
		}
		_ = q.DeleteUserRole(ctx, uid)
		_ = q.UpsertUserRole(ctx, gen.UpsertUserRoleParams{UserID: uid, RoleID: string(roleID)})
		if u, err := q.AdminGetUser(ctx, uid); err == nil {
			audit.AdminUsersRoleAssign(ctx, uid.String(), u.Alias, string(roleID))
		}
		assigned++
	}
	return api.RoleAssignmentResult{
		RoleKey:       roleID,
		AssignedCount: assigned,
	}, nil
}

// Row converters.

func adminUserRowToAPI(row gen.ListUsersRow, roles []gen.Role) api.User {
	reset := bool(row.RequirePasswordChange)
	u := api.User{
		Id:                    openapi_types.UUID(row.ID),
		Alias:                 row.Alias,
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
		TwoFactorEnabled:      boolPtr(false),
		PasswordResetRequired: &reset,
		Roles:                 adminRolesToAPI(roles),
	}
	if row.FirstName.Valid {
		u.FirstName = &row.FirstName.String
	}
	if row.LastName.Valid {
		u.LastName = &row.LastName.String
	}
	if row.Email.Valid {
		e := openapi_types.Email(row.Email.String)
		u.Email = &e
	}
	if row.PhotoUrl.Valid {
		u.PhotoUrl = &row.PhotoUrl.String
	}
	return u
}

func adminCreateRowToAPI(row gen.AdminCreateUserRow, roles []gen.Role) api.User {
	reset := bool(row.RequirePasswordChange)
	u := api.User{
		Id:                    openapi_types.UUID(row.ID),
		Alias:                 row.Alias,
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
		TwoFactorEnabled:      boolPtr(false),
		PasswordResetRequired: &reset,
		Roles:                 adminRolesToAPI(roles),
	}
	if row.FirstName.Valid {
		u.FirstName = &row.FirstName.String
	}
	if row.LastName.Valid {
		u.LastName = &row.LastName.String
	}
	if row.Email.Valid {
		e := openapi_types.Email(row.Email.String)
		u.Email = &e
	}
	if row.PhotoUrl.Valid {
		u.PhotoUrl = &row.PhotoUrl.String
	}
	return u
}

func adminGetRowToAPI(row gen.AdminGetUserRow, roles []gen.Role) api.User {
	reset := bool(row.RequirePasswordChange)
	u := api.User{
		Id:                    openapi_types.UUID(row.ID),
		Alias:                 row.Alias,
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
		TwoFactorEnabled:      boolPtr(false),
		PasswordResetRequired: &reset,
		Roles:                 adminRolesToAPI(roles),
	}
	if row.FirstName.Valid {
		u.FirstName = &row.FirstName.String
	}
	if row.LastName.Valid {
		u.LastName = &row.LastName.String
	}
	if row.Email.Valid {
		e := openapi_types.Email(row.Email.String)
		u.Email = &e
	}
	if row.PhotoUrl.Valid {
		u.PhotoUrl = &row.PhotoUrl.String
	}
	return u
}

func adminUpdateRowToAPI(row gen.AdminUpdateUserRow, roles []gen.Role) api.User {
	reset := bool(row.RequirePasswordChange)
	u := api.User{
		Id:                    openapi_types.UUID(row.ID),
		Alias:                 row.Alias,
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
		TwoFactorEnabled:      boolPtr(false),
		PasswordResetRequired: &reset,
		Roles:                 adminRolesToAPI(roles),
	}
	if row.FirstName.Valid {
		u.FirstName = &row.FirstName.String
	}
	if row.LastName.Valid {
		u.LastName = &row.LastName.String
	}
	if row.Email.Valid {
		e := openapi_types.Email(row.Email.String)
		u.Email = &e
	}
	if row.PhotoUrl.Valid {
		u.PhotoUrl = &row.PhotoUrl.String
	}
	return u
}

func listUsersByRoleRowToAPI(row gen.ListUsersByRoleRow, roles []gen.Role) api.User {
	reset := bool(row.RequirePasswordChange)
	u := api.User{
		Id:                    openapi_types.UUID(row.ID),
		Alias:                 row.Alias,
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
		TwoFactorEnabled:      boolPtr(false),
		PasswordResetRequired: &reset,
		Roles:                 adminRolesToAPI(roles),
	}
	if row.FirstName.Valid {
		u.FirstName = &row.FirstName.String
	}
	if row.LastName.Valid {
		u.LastName = &row.LastName.String
	}
	if row.Email.Valid {
		e := openapi_types.Email(row.Email.String)
		u.Email = &e
	}
	return u
}

func adminRolesToAPI(rows []gen.Role) []api.Role {
	if len(rows) == 0 {
		return []api.Role{}
	}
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
