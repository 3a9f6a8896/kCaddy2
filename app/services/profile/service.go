package profile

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
	ErrInvalidCurrentPassword = errors.New("invalid current password")
	ErrPasswordPolicy         = errors.New("password policy")
	ErrPasswordFrozen         = errors.New("password frozen old policy")
	ErrDeviceNotFound         = errors.New("device not found")
	ErrSessionNotFound        = errors.New("session not found")
	ErrEnrollmentNotFound     = errors.New("totp enrollment not found")
	ErrInvalidTotpCode        = errors.New("invalid totp code")
)

type Service struct {
	db       *store.DB     // nil = memory mode
	notifier port.Notifier // nil = no WS broadcasts

	// memory-mode fields
	mu      sync.RWMutex
	records map[string]*record
}

type record struct {
	profile       api.Profile
	password      string
	devices       map[openapi_types.UUID]api.TwoFactorDevice
	sessions      map[openapi_types.UUID]api.Session
	engagements   map[openapi_types.UUID]api.ProfileEngagementItem
	enrollments   map[openapi_types.UUID]struct{}
	sessionTokens map[openapi_types.UUID]string
}

func NewService() *Service {
	svc := &Service{
		records: map[string]*record{},
	}

	svc.seed("admin", true)
	svc.seed("analyst", false)

	return svc
}

func (s *Service) GetProfile(username string, profileID openapi_types.UUID, isAdmin bool) api.Profile {
	if s.db != nil {
		return s.dbGetProfile(username, profileID, isAdmin)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.ensureLocked(username, profileID, isAdmin)
	return rec.profile
}

func (s *Service) UpdateProfile(username string, profileID openapi_types.UUID, isAdmin bool, patch api.ProfileUpdate) api.Profile {
	if s.db != nil {
		return s.dbUpdateProfile(username, profileID, isAdmin, patch)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.ensureLocked(username, profileID, isAdmin)
	if patch.Alias != nil {
		rec.profile.Alias = *patch.Alias
	}
	if patch.FirstName != nil {
		rec.profile.FirstName = patch.FirstName
	}
	if patch.LastName != nil {
		rec.profile.LastName = patch.LastName
	}
	if patch.Email != nil {
		rec.profile.Email = patch.Email
	}
	if patch.PhotoUrl != nil {
		rec.profile.PhotoUrl = patch.PhotoUrl
	}
	return rec.profile
}

func (s *Service) ChangePassword(username, currentAccessToken string, req api.ChangePasswordRequest) (api.PasswordChangeResult, error) {
	if s.db != nil {
		return s.dbChangePassword(username, currentAccessToken, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.records[username]
	if !ok {
		return api.PasswordChangeResult{}, ErrInvalidCurrentPassword
	}
	if req.CurrentPassword != rec.password {
		return api.PasswordChangeResult{}, ErrInvalidCurrentPassword
	}
	if len(req.NewPassword) < 8 {
		return api.PasswordChangeResult{}, ErrPasswordPolicy
	}
	if req.NewPassword == "frozen" {
		return api.PasswordChangeResult{}, ErrPasswordFrozen
	}

	rec.password = req.NewPassword
	revoked := int32(0)
	for id, session := range rec.sessions {
		if session.IsCurrent {
			continue
		}
		delete(rec.sessions, id)
		delete(rec.sessionTokens, id)
		revoked++
	}
	currentRevoked := false
	return api.PasswordChangeResult{
		SessionsRevoked:       revoked,
		CurrentSessionRevoked: &currentRevoked,
	}, nil
}

func (s *Service) EnrollTotp(username string) api.TotpEnrollment {
	if s.db != nil {
		return s.dbEnrollTotp(username)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.ensureLocked(username, newUUID(), false)
	enrollmentID := newUUID()
	rec.enrollments[enrollmentID] = struct{}{}

	return api.TotpEnrollment{
		EnrollmentId: enrollmentID,
		OtpauthUri:   fmt.Sprintf("otpauth://totp/kcaddy:%s?secret=%s&issuer=kcaddy", username, randomToken()),
		Secret:       randomToken()[:16],
	}
}

func (s *Service) ConfirmTotp(username string, req api.TotpConfirmRequest) (api.TwoFactorDevice, error) {
	if s.db != nil {
		return s.dbConfirmTotp(username, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.records[username]
	if !ok {
		return api.TwoFactorDevice{}, ErrEnrollmentNotFound
	}
	if _, ok := rec.enrollments[req.EnrollmentId]; !ok {
		return api.TwoFactorDevice{}, ErrEnrollmentNotFound
	}
	delete(rec.enrollments, req.EnrollmentId)

	label := "Authenticator app"
	device := api.TwoFactorDevice{
		Id:        newUUID(),
		Kind:      api.Totp,
		Label:     &label,
		CreatedAt: time.Now().UTC(),
	}
	rec.devices[device.Id] = device
	return device, nil
}

func (s *Service) BeginPasskeyRegistration(username string) api.PasskeyRegistrationOptions {
	if s.db != nil {
		return s.dbBeginPasskeyRegistration(username)
	}
	_ = username
	return api.PasskeyRegistrationOptions{
		RegistrationId: newUUID(),
		PublicKey: map[string]interface{}{
			"challenge": randomToken(),
			"rp":        map[string]string{"name": "kcaddy"},
		},
	}
}

func (s *Service) FinishPasskeyRegistration(username string, req api.PasskeyRegistrationResult) (api.TwoFactorDevice, error) {
	if s.db != nil {
		return s.dbFinishPasskeyRegistration(username, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.records[username]
	if !ok {
		return api.TwoFactorDevice{}, ErrDeviceNotFound
	}

	label := "Passkey device"
	if req.Label != nil {
		label = *req.Label
	}
	device := api.TwoFactorDevice{
		Id:        newUUID(),
		Kind:      api.Passkey,
		Label:     &label,
		CreatedAt: time.Now().UTC(),
	}
	rec.devices[device.Id] = device
	return device, nil
}

func (s *Service) ListTwoFactorDevices(username string) api.TwoFactorDeviceList {
	if s.db != nil {
		return s.dbListTwoFactorDevices(username)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.records[username]
	if !ok {
		return api.TwoFactorDeviceList{Data: []api.TwoFactorDevice{}, NextCursor: nil}
	}

	devices := make([]api.TwoFactorDevice, 0, len(rec.devices))
	for _, device := range rec.devices {
		devices = append(devices, device)
	}
	return api.TwoFactorDeviceList{Data: devices, NextCursor: nil}
}

func (s *Service) DeleteTwoFactorDevice(username string, deviceID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbDeleteTwoFactorDevice(username, deviceID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.records[username]
	if !ok {
		return ErrDeviceNotFound
	}
	if _, ok := rec.devices[deviceID]; !ok {
		return ErrDeviceNotFound
	}
	delete(rec.devices, deviceID)
	return nil
}

func (s *Service) ListSessions(username, currentAccessToken string) api.SessionList {
	if s.db != nil {
		return s.dbListSessions(username, currentAccessToken)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.records[username]
	if !ok {
		return api.SessionList{Data: []api.Session{}, NextCursor: nil}
	}

	sessions := make([]api.Session, 0, len(rec.sessions))
	for _, session := range rec.sessions {
		sessions = append(sessions, session)
	}
	return api.SessionList{Data: sessions, NextCursor: nil}
}

func (s *Service) RevokeSessions(username, currentAccessToken string, scope api.BulkSessionRevokeRequestScope) api.SessionRevokeResult {
	if s.db != nil {
		return s.dbRevokeSessions(username, currentAccessToken, scope)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.records[username]
	if !ok {
		return api.SessionRevokeResult{}
	}

	var revoked int32
	currentRevoked := false
	for id, session := range rec.sessions {
		if scope == api.AllExceptCurrent && session.IsCurrent {
			continue
		}
		if session.IsCurrent {
			currentRevoked = true
		}
		delete(rec.sessions, id)
		delete(rec.sessionTokens, id)
		revoked++
	}
	return api.SessionRevokeResult{
		RevokedCount:          revoked,
		CurrentSessionRevoked: currentRevoked,
	}
}

func (s *Service) RevokeSession(username, currentAccessToken string, sessionID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbRevokeSession(username, currentAccessToken, sessionID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.records[username]
	if !ok {
		return ErrSessionNotFound
	}
	if _, ok := rec.sessions[sessionID]; !ok {
		return ErrSessionNotFound
	}
	delete(rec.sessions, sessionID)
	delete(rec.sessionTokens, sessionID)
	return nil
}

func (s *Service) ListEngagements(username string) api.ProfileEngagementList {
	if s.db != nil {
		return s.dbListEngagements(username)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.records[username]
	if !ok {
		return api.ProfileEngagementList{Data: []api.ProfileEngagementItem{}, NextCursor: nil}
	}

	out := make([]api.ProfileEngagementItem, 0, len(rec.engagements))
	for _, item := range rec.engagements {
		out = append(out, item)
	}
	return api.ProfileEngagementList{
		Data:       out,
		NextCursor: nil,
	}
}

func (s *Service) seed(username string, isAdmin bool) {
	profileID := newUUID()
	roleName := "User"
	roleID := "user"
	if isAdmin {
		roleName = "Administrator"
		roleID = "admin"
	}

	email := openapi_types.Email(fmt.Sprintf("%s@example.com", username))
	first := username
	last := "user"

	rec := &record{
		profile: api.Profile{
			Id:        profileID,
			Alias:     username,
			FirstName: &first,
			LastName:  &last,
			Email:     &email,
			PhotoUrl:  nil,
			Roles: []api.Role{
				{Id: roleID, Name: roleName},
			},
		},
		password:      "password",
		devices:       map[openapi_types.UUID]api.TwoFactorDevice{},
		sessions:      map[openapi_types.UUID]api.Session{},
		engagements:   map[openapi_types.UUID]api.ProfileEngagementItem{},
		enrollments:   map[openapi_types.UUID]struct{}{},
		sessionTokens: map[openapi_types.UUID]string{},
	}

	current := true
	now := time.Now().UTC()
	sessionID := newUUID()
	rec.sessions[sessionID] = api.Session{
		Id:           sessionID,
		AccessToken:  randomToken(),
		TokenType:    api.Bearer,
		IsCurrent:    current,
		ExpiresAt:    now.Add(1 * time.Hour),
		CreatedAt:    &now,
		LastActiveAt: &now,
	}

	for i := 0; i < 2; i++ {
		itemID := newUUID()
		rec.engagements[itemID] = api.ProfileEngagementItem{
			Id:             itemID,
			Name:           fmt.Sprintf("Engagement %d", i+1),
			Alias:          fmt.Sprintf("eng-%d", i+1),
			Active:         true,
			EngagementRole: "user",
		}
	}

	s.records[username] = rec
}

func (s *Service) ensureLocked(username string, profileID openapi_types.UUID, isAdmin bool) *record {
	if rec, ok := s.records[username]; ok {
		return rec
	}

	roleName := "User"
	roleID := "user"
	if isAdmin {
		roleName = "Administrator"
		roleID = "admin"
	}
	email := openapi_types.Email(fmt.Sprintf("%s@example.com", username))
	first := username
	last := "user"
	rec := &record{
		profile: api.Profile{
			Id:        profileID,
			Alias:     username,
			FirstName: &first,
			LastName:  &last,
			Email:     &email,
			Roles: []api.Role{
				{Id: roleID, Name: roleName},
			},
		},
		password:      "password",
		devices:       map[openapi_types.UUID]api.TwoFactorDevice{},
		sessions:      map[openapi_types.UUID]api.Session{},
		engagements:   map[openapi_types.UUID]api.ProfileEngagementItem{},
		enrollments:   map[openapi_types.UUID]struct{}{},
		sessionTokens: map[openapi_types.UUID]string{},
	}
	s.records[username] = rec
	return rec
}

func randomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("profile random token: %v", err))
	}
	return fmt.Sprintf("%x", buf)
}

func newUUID() openapi_types.UUID {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("profile random uuid: %v", err))
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return openapi_types.UUID(buf)
}
