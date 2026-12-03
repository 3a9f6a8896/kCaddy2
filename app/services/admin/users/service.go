package users

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

var (
	ErrUserNotFound        = errors.New("user not found")
	ErrRoleNotFound        = errors.New("role not found")
	ErrUserSessionNotFound = errors.New("user session not found")
	ErrUserDeviceNotFound  = errors.New("user device not found")
)

type Service struct {
	db       *store.DB     // nil = memory mode
	notifier port.Notifier // nil = no WS broadcasts

	// memory-mode fields
	mu    sync.RWMutex
	users map[openapi_types.UUID]*userRecord
	roles map[api.RoleKey]api.Role
}

type userRecord struct {
	user     api.User
	password string
	deleted  bool
	sessions map[openapi_types.UUID]api.Session
	devices  map[openapi_types.UUID]api.TwoFactorDevice
}

func NewService() *Service {
	svc := &Service{
		users: map[openapi_types.UUID]*userRecord{},
		roles: map[api.RoleKey]api.Role{
			"admin":  {Id: "admin", Name: "Administrator", Description: strPtr("Full system access")},
			"user":   {Id: "user", Name: "User", Description: strPtr("Standard user")},
			"reader": {Id: "reader", Name: "Reader", Description: strPtr("Read only")},
		},
	}

	svc.seed("admin", []api.RoleKey{"admin"}, true)
	svc.seed("analyst", []api.RoleKey{"user"}, false)
	svc.seed("reader-one", []api.RoleKey{"reader"}, false)
	svc.seed("operator", []api.RoleKey{"user"}, true)
	svc.seed("auditor", []api.RoleKey{"reader"}, true)

	return svc
}

func (s *Service) ListUsers() api.UserList {
	if s.db != nil {
		return s.dbListUsers()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]api.User, 0, len(s.users))
	for _, rec := range s.users {
		if rec.deleted {
			continue
		}
		out = append(out, rec.user)
	}
	return api.UserList{Data: out, NextCursor: nil}
}

func (s *Service) CreateUser(req api.UserCreate) (api.User, error) {
	if s.db != nil {
		return s.dbCreateUser(req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	userRoles, err := s.rolesForKeys(req.RoleKeys)
	if err != nil {
		return api.User{}, err
	}
	if len(userRoles) == 0 {
		userRoles = []api.Role{s.roles["user"]}
	}
	now := time.Now().UTC()
	userID := newUUID()
	user := api.User{
		Id:                    userID,
		Alias:                 req.Alias,
		CreatedAt:             now,
		UpdatedAt:             now,
		Email:                 req.Email,
		FirstName:             req.FirstName,
		LastName:              req.LastName,
		Roles:                 userRoles,
		PasswordResetRequired: req.RequirePasswordChange,
		TwoFactorEnabled:      boolPtr(false),
	}
	rec := &userRecord{
		user:     user,
		password: req.Password,
		sessions: map[openapi_types.UUID]api.Session{},
		devices:  map[openapi_types.UUID]api.TwoFactorDevice{},
	}
	s.users[userID] = rec
	return user, nil
}

func (s *Service) GetUser(userID openapi_types.UUID) (api.User, error) {
	if s.db != nil {
		return s.dbGetUser(userID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return api.User{}, ErrUserNotFound
	}
	return rec.user, nil
}

func (s *Service) UpdateUser(userID openapi_types.UUID, req api.UserUpdate) (api.User, error) {
	if s.db != nil {
		return s.dbUpdateUser(userID, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return api.User{}, ErrUserNotFound
	}
	if req.Alias != nil {
		rec.user.Alias = *req.Alias
	}
	if req.FirstName != nil {
		rec.user.FirstName = req.FirstName
	}
	if req.LastName != nil {
		rec.user.LastName = req.LastName
	}
	if req.Email != nil {
		rec.user.Email = req.Email
	}
	if req.PhotoUrl != nil {
		rec.user.PhotoUrl = req.PhotoUrl
	}
	if req.RoleKeys != nil {
		userRoles, err := s.rolesForKeys(req.RoleKeys)
		if err != nil {
			return api.User{}, err
		}
		rec.user.Roles = userRoles
	}
	rec.user.UpdatedAt = time.Now().UTC()
	return rec.user, nil
}

func (s *Service) DeleteUser(userID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbDeleteUser(userID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return ErrUserNotFound
	}
	rec.deleted = true
	rec.user.UpdatedAt = time.Now().UTC()
	return nil
}

func (s *Service) DeleteUsers(req api.BulkIdRequest) api.BulkDeleteResult {
	if s.db != nil {
		return s.dbDeleteUsers(req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var deleted int32
	for _, id := range req.Ids {
		rec, ok := s.users[id]
		if !ok || rec.deleted {
			continue
		}
		rec.deleted = true
		rec.user.UpdatedAt = time.Now().UTC()
		deleted++
	}
	return api.BulkDeleteResult{DeletedCount: deleted}
}

func (s *Service) SetUserPassword(userID openapi_types.UUID, req api.AdminSetPasswordRequest) (api.PasswordChangeResult, error) {
	if s.db != nil {
		return s.dbSetUserPassword(userID, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return api.PasswordChangeResult{}, ErrUserNotFound
	}
	rec.password = req.NewPassword
	rec.user.PasswordResetRequired = req.RequirePasswordChange

	revoked := int32(len(rec.sessions))
	rec.sessions = map[openapi_types.UUID]api.Session{}
	current := false
	return api.PasswordChangeResult{
		SessionsRevoked:       revoked,
		CurrentSessionRevoked: &current,
	}, nil
}

func (s *Service) ListUserSessions(userID openapi_types.UUID) (api.SessionList, error) {
	if s.db != nil {
		return s.dbListUserSessions(userID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return api.SessionList{}, ErrUserNotFound
	}
	out := make([]api.Session, 0, len(rec.sessions))
	for _, session := range rec.sessions {
		out = append(out, session)
	}
	return api.SessionList{Data: out, NextCursor: nil}, nil
}

func (s *Service) RevokeUserSessions(userID openapi_types.UUID) (api.SessionRevokeResult, error) {
	if s.db != nil {
		return s.dbRevokeUserSessions(userID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return api.SessionRevokeResult{}, ErrUserNotFound
	}
	revoked := int32(len(rec.sessions))
	rec.sessions = map[openapi_types.UUID]api.Session{}
	return api.SessionRevokeResult{
		RevokedCount:          revoked,
		CurrentSessionRevoked: false,
	}, nil
}

func (s *Service) RevokeUserSession(userID, sessionID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbRevokeUserSession(userID, sessionID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return ErrUserNotFound
	}
	if _, ok := rec.sessions[sessionID]; !ok {
		return ErrUserSessionNotFound
	}
	delete(rec.sessions, sessionID)
	return nil
}

func (s *Service) ListUserTwoFactorDevices(userID openapi_types.UUID) (api.TwoFactorDeviceList, error) {
	if s.db != nil {
		return s.dbListUserTwoFactorDevices(userID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return api.TwoFactorDeviceList{}, ErrUserNotFound
	}
	out := make([]api.TwoFactorDevice, 0, len(rec.devices))
	for _, device := range rec.devices {
		out = append(out, device)
	}
	return api.TwoFactorDeviceList{Data: out, NextCursor: nil}, nil
}

func (s *Service) DeleteUserTwoFactorDevice(userID, deviceID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbDeleteUserDevice(userID, deviceID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.users[userID]
	if !ok || rec.deleted {
		return ErrUserNotFound
	}
	if _, ok := rec.devices[deviceID]; !ok {
		return ErrUserDeviceNotFound
	}
	delete(rec.devices, deviceID)
	rec.user.TwoFactorEnabled = boolPtr(len(rec.devices) > 0)
	return nil
}

func (s *Service) ListRoles() api.RoleList {
	if s.db != nil {
		return s.dbListRoles()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]api.Role, 0, len(s.roles))
	for _, role := range s.roles {
		out = append(out, role)
	}
	return api.RoleList{Data: out, NextCursor: nil}
}

func (s *Service) ListRoleUsers(roleID api.RoleKey) (api.UserList, error) {
	if s.db != nil {
		return s.dbListRoleUsers(roleID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.roles[roleID]; !ok {
		return api.UserList{}, ErrRoleNotFound
	}
	out := make([]api.User, 0)
	for _, rec := range s.users {
		if rec.deleted {
			continue
		}
		for _, role := range rec.user.Roles {
			if role.Id == roleID {
				out = append(out, rec.user)
				break
			}
		}
	}
	return api.UserList{Data: out, NextCursor: nil}, nil
}

func (s *Service) AssignUsersToRole(roleID api.RoleKey, req api.RoleAssignmentRequest) (api.RoleAssignmentResult, error) {
	if s.db != nil {
		return s.dbAssignUsersToRole(roleID, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	role, ok := s.roles[roleID]
	if !ok {
		return api.RoleAssignmentResult{}, ErrRoleNotFound
	}

	var assigned int32
	for _, userID := range req.UserIds {
		rec, ok := s.users[userID]
		if !ok || rec.deleted {
			continue
		}
		rec.user.Roles = []api.Role{role}
		rec.user.UpdatedAt = time.Now().UTC()
		assigned++
	}
	return api.RoleAssignmentResult{
		RoleKey:       roleID,
		AssignedCount: assigned,
	}, nil
}

func (s *Service) seed(alias string, roleKeys []api.RoleKey, withTwoFactor bool) {
	now := time.Now().UTC()
	email := openapi_types.Email(fmt.Sprintf("%s@example.com", alias))
	id := newUUID()

	roles := make([]api.Role, 0, len(roleKeys))
	for _, key := range roleKeys {
		if role, ok := s.roles[key]; ok {
			roles = append(roles, role)
		}
	}
	if len(roles) == 0 {
		roles = append(roles, s.roles["user"])
	}

	first := alias
	last := "user"
	user := api.User{
		Id:               id,
		Alias:            alias,
		CreatedAt:        now,
		UpdatedAt:        now,
		FirstName:        &first,
		LastName:         &last,
		Email:            &email,
		Roles:            roles,
		TwoFactorEnabled: boolPtr(withTwoFactor),
	}
	rec := &userRecord{
		user:     user,
		password: "password",
		sessions: map[openapi_types.UUID]api.Session{},
		devices:  map[openapi_types.UUID]api.TwoFactorDevice{},
	}

	for i := 0; i < 2; i++ {
		sessionID := newUUID()
		isCurrent := i == 0
		rec.sessions[sessionID] = api.Session{
			Id:           sessionID,
			AccessToken:  randomToken(),
			TokenType:    api.Bearer,
			ExpiresAt:    now.Add(2 * time.Hour),
			IsCurrent:    isCurrent,
			CreatedAt:    &now,
			LastActiveAt: &now,
		}
	}

	if withTwoFactor {
		label := "Authenticator app"
		deviceID := newUUID()
		rec.devices[deviceID] = api.TwoFactorDevice{
			Id:        deviceID,
			Kind:      api.Totp,
			Label:     &label,
			CreatedAt: now.Add(-24 * time.Hour),
		}
	}

	s.users[id] = rec
}

func (s *Service) rolesForKeys(keys *[]api.RoleKey) ([]api.Role, error) {
	if keys == nil {
		return nil, nil
	}
	out := make([]api.Role, 0, len(*keys))
	for _, key := range *keys {
		role, ok := s.roles[key]
		if !ok {
			return nil, ErrRoleNotFound
		}
		out = append(out, role)
	}
	return out, nil
}

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func randomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("users random token: %v", err))
	}
	return fmt.Sprintf("%x", buf)
}

func newUUID() openapi_types.UUID {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("users random uuid: %v", err))
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return openapi_types.UUID(buf)
}
