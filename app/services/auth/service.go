// Package auth provides transport-agnostic authentication services.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"context"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/platform/token"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Cookie name constants — re-exported from platform/token for backward compatibility.
const (
	RememberMeCookie  = token.RememberMeCookie
	AccessTokenCookie = token.AccessTokenCookie
)

// Err* are aliases to port-level sentinels so callers that already use auth.Err*
// keep working; the authoritative definitions live in app/port/errors.go.
var (
	ErrInvalidCredentials = port.ErrInvalidCredentials
	ErrAccountLocked      = port.ErrAccountLocked
	ErrUnauthorized       = port.ErrUnauthorized
	ErrInvalidResetToken  = port.ErrInvalidResetToken
	ErrPasswordPolicy     = port.ErrPasswordPolicy
)

// Service implements P0 auth flows. When db is non-nil, uses PostgreSQL; otherwise in-memory.
type Service struct {
	db *store.DB // nil = memory mode

	// memory-mode fields
	mu             sync.RWMutex
	users          map[string]*account
	sessions       map[string]*sessionRecord
	challenges     map[openapi_types.UUID]*challengeRecord
	resetTokens    map[string]string
	rememberTokens map[string]string
}

type accountKind int

const (
	accountNormal accountKind = iota
	accountLocked
	accountSecondFactor
	accountForcedReset
)

type account struct {
	username string
	password string
	kind     accountKind
	profile  api.Profile
	roles    []api.Role
	isAdmin  bool
}

type sessionRecord struct {
	session api.Session
	user    string
}

type challengeRecord struct {
	username string
	methods  []api.SecondFactorChallengeMethods
}

// NewMemoryService returns a dev auth store aligned with MSW MOCK_CREDENTIALS.
func NewMemoryService() *Service {
	adminRole := api.Role{Id: "admin", Name: "Administrator", Description: strPtr("Full system access")}
	userRole := api.Role{Id: "user", Name: "User", Description: strPtr("Standard user")}

	s := &Service{
		users:          make(map[string]*account),
		sessions:       make(map[string]*sessionRecord),
		challenges:     make(map[openapi_types.UUID]*challengeRecord),
		resetTokens:    make(map[string]string),
		rememberTokens: make(map[string]string),
	}

	baseProfile := func(id openapi_types.UUID, alias string, roles []api.Role) api.Profile {
		return api.Profile{
			Id:    id,
			Alias: alias,
			Roles: roles,
		}
	}

	s.users["admin"] = &account{
		username: "admin",
		password: "password",
		kind:     accountNormal,
		profile:  baseProfile(openapi_types.UUID([16]byte{0x01, 0x8e, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 1}), "admin", []api.Role{adminRole}),
		roles:    []api.Role{adminRole},
		isAdmin:  true,
	}
	s.users["locked"] = &account{
		username: "locked",
		password: "password",
		kind:     accountLocked,
		profile:  baseProfile(openapi_types.UUID([16]byte{0x01, 0x8e, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 2}), "locked", []api.Role{adminRole}),
		roles:    []api.Role{adminRole},
		isAdmin:  true,
	}
	s.users["2fa"] = &account{
		username: "2fa",
		password: "password",
		kind:     accountSecondFactor,
		profile:  baseProfile(openapi_types.UUID([16]byte{0x01, 0x8e, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 3}), "2fa", []api.Role{adminRole}),
		roles:    []api.Role{adminRole},
		isAdmin:  true,
	}
	s.users["reset"] = &account{
		username: "reset",
		password: "password",
		kind:     accountForcedReset,
		profile:  baseProfile(openapi_types.UUID([16]byte{0x01, 0x8e, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 4}), "reset", []api.Role{adminRole}),
		roles:    []api.Role{adminRole},
		isAdmin:  true,
	}
	s.users["analyst"] = &account{
		username: "analyst",
		password: "password",
		kind:     accountNormal,
		profile:  baseProfile(openapi_types.UUID([16]byte{0x01, 0x8e, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 5}), "analyst", []api.Role{userRole}),
		roles:    []api.Role{userRole},
		isAdmin:  false,
	}

	return s
}

// ResolveBearer resolves an access token into principal identity data.
func (s *Service) ResolveBearer(accessToken string) (string, bool, openapi_types.UUID, error) {
	if s.db != nil {
		return s.dbResolveBearer(accessToken)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.sessions[accessToken]
	if !ok {
		return "", false, openapi_types.UUID{}, ErrUnauthorized
	}
	user, ok := s.users[rec.user]
	if !ok {
		return "", false, openapi_types.UUID{}, ErrUnauthorized
	}

	return user.username, user.isAdmin, user.profile.Id, nil
}

// Login authenticates username/password and returns a discriminated LoginResult.
func (s *Service) Login(req api.LoginRequest) (api.LoginResult, error) {
	if s.db != nil {
		result, _, err := s.dbLogin(req)
		return result, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[req.Username]
	if !ok {
		return api.LoginResult{}, ErrInvalidCredentials
	}
	if user.kind == accountLocked {
		return api.LoginResult{}, ErrAccountLocked
	}
	if user.password != req.Password {
		return api.LoginResult{}, ErrInvalidCredentials
	}

	switch user.kind {
	case accountSecondFactor:
		challengeID := newUUID()
		s.challenges[challengeID] = &challengeRecord{
			username: user.username,
			methods: []api.SecondFactorChallengeMethods{
				api.SecondFactorChallengeMethodsTotp,
				api.SecondFactorChallengeMethodsPasskey,
			},
		}
		return api.LoginResult{
			Status: api.SecondFactorRequired,
			Challenge: &api.SecondFactorChallenge{
				ChallengeId: challengeID,
				Methods:     s.challenges[challengeID].methods,
			},
		}, nil
	case accountForcedReset:
		token := randomToken()
		s.resetTokens[token] = user.username
		required := true
		return api.LoginResult{
			Status:                api.PasswordResetRequired,
			PasswordResetRequired: &required,
			ResetToken:            &token,
		}, nil
	default:
		session, remember, err := s.createSessionLocked(user, extendRequested(req.Extend30Days))
		if err != nil {
			return api.LoginResult{}, err
		}
		_ = remember
		return api.LoginResult{
			Status:  api.Authenticated,
			Session: &session,
		}, nil
	}
}

// LoginWithEffects is like Login but returns remember-me cookie value when requested.
func (s *Service) LoginWithEffects(req api.LoginRequest) (api.LoginResult, *port.LoginSideEffect, error) {
	if s.db != nil {
		return s.dbLogin(req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[req.Username]
	if !ok {
		return api.LoginResult{}, nil, ErrInvalidCredentials
	}
	if user.kind == accountLocked {
		return api.LoginResult{}, nil, ErrAccountLocked
	}
	if user.password != req.Password {
		return api.LoginResult{}, nil, ErrInvalidCredentials
	}

	switch user.kind {
	case accountSecondFactor:
		challengeID := newUUID()
		s.challenges[challengeID] = &challengeRecord{
			username: user.username,
			methods: []api.SecondFactorChallengeMethods{
				api.SecondFactorChallengeMethodsTotp,
				api.SecondFactorChallengeMethodsPasskey,
			},
		}
		return api.LoginResult{
			Status: api.SecondFactorRequired,
			Challenge: &api.SecondFactorChallenge{
				ChallengeId: challengeID,
				Methods:     s.challenges[challengeID].methods,
			},
		}, nil, nil
	case accountForcedReset:
		token := randomToken()
		s.resetTokens[token] = user.username
		required := true
		return api.LoginResult{
			Status:                api.PasswordResetRequired,
			PasswordResetRequired: &required,
			ResetToken:            &token,
		}, nil, nil
	default:
		session, remember, err := s.createSessionLocked(user, extendRequested(req.Extend30Days))
		if err != nil {
			return api.LoginResult{}, nil, err
		}
		var fx *port.LoginSideEffect
		if remember != "" {
			fx = &port.LoginSideEffect{RememberCookie: remember}
		}
		return api.LoginResult{Status: api.Authenticated, Session: &session}, fx, nil
	}
}

// SubmitSecondFactor completes a pending challenge.
func (s *Service) SubmitSecondFactor(req api.SecondFactorRequest) (api.LoginResult, error) {
	if s.db != nil {
		return s.dbSubmitSecondFactor(req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	ch, ok := s.challenges[req.ChallengeId]
	if !ok {
		return api.LoginResult{}, ErrInvalidCredentials
	}
	if req.Method == api.SecondFactorRequestMethodTotp && req.TotpCode != nil && *req.TotpCode == "000000" {
		return api.LoginResult{}, ErrInvalidCredentials
	}

	user := s.users[ch.username]
	delete(s.challenges, req.ChallengeId)

	session, _, err := s.createSessionLocked(user, false)
	if err != nil {
		return api.LoginResult{}, err
	}
	return api.LoginResult{Status: api.Authenticated, Session: &session}, nil
}

// RefreshSession rotates a remember-me cookie into a fresh session.
func (s *Service) RefreshSession(rememberToken string) (api.Session, string, error) {
	if s.db != nil {
		return s.dbRefreshSession(rememberToken)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	access, ok := s.rememberTokens[rememberToken]
	if !ok {
		return api.Session{}, "", ErrUnauthorized
	}
	rec, ok := s.sessions[access]
	if !ok {
		delete(s.rememberTokens, rememberToken)
		return api.Session{}, "", ErrUnauthorized
	}
	user := s.users[rec.user]
	delete(s.sessions, access)
	delete(s.rememberTokens, rememberToken)

	session, newRemember, err := s.createSessionLocked(user, true)
	if err != nil {
		return api.Session{}, "", err
	}
	return session, newRemember, nil
}

// Logout invalidates the bearer session and remember-me token.
func (s *Service) Logout(accessToken, rememberToken string) {
	if s.db != nil {
		s.dbLogout(accessToken, rememberToken)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var username string
	if accessToken != "" {
		if rec, ok := s.sessions[accessToken]; ok {
			username = rec.user
		}
	}
	if username != "" {
		audit.AuthLogout(context.Background(), username, "")
		for token, rec := range s.sessions {
			if rec.user == username {
				delete(s.sessions, token)
			}
		}
	} else if accessToken != "" {
		delete(s.sessions, accessToken)
	}
	for rt, access := range s.rememberTokens {
		if _, ok := s.sessions[access]; !ok {
			delete(s.rememberTokens, rt)
		}
	}
	if rememberToken != "" {
		delete(s.rememberTokens, rememberToken)
	}
}

// ForcedPasswordReset completes first-login reset and returns a session.
func (s *Service) ForcedPasswordReset(req api.ForcedPasswordResetRequest) (api.Session, error) {
	if s.db != nil {
		return s.dbForcedPasswordReset(req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	username, ok := s.resetTokens[req.ResetToken]
	if !ok {
		return api.Session{}, ErrInvalidResetToken
	}
	if req.NewPassword != req.NewPasswordConfirm || req.NewPassword == "" {
		return api.Session{}, ErrPasswordPolicy
	}

	user := s.users[username]
	delete(s.resetTokens, req.ResetToken)
	user.kind = accountNormal
	user.password = req.NewPassword

	session, _, err := s.createSessionLocked(user, false)
	return session, err
}

// UpdatePassword sets the login password for an existing user (e.g. after profile password change).
func (s *Service) UpdatePassword(username, newPassword string) error {
	if s.db != nil {
		return s.dbUpdatePassword(username, newPassword)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[username]
	if !ok {
		return ErrUnauthorized
	}
	user.password = newPassword
	return nil
}

// Me returns app-shell bootstrap for a valid bearer token.
func (s *Service) Me(accessToken string) (api.MeResponse, error) {
	if s.db != nil {
		return s.dbMe(accessToken)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec, ok := s.sessions[accessToken]
	if !ok {
		return api.MeResponse{}, ErrUnauthorized
	}
	user := s.users[rec.user]
	sess := rec.session
	return api.MeResponse{
		User:    user.profile,
		Roles:   append([]api.Role(nil), user.roles...),
		IsAdmin: user.isAdmin,
		Session: &sess,
	}, nil
}

func (s *Service) createSessionLocked(user *account, remember bool) (api.Session, string, error) {
	token := randomToken()
	id := newUUID()
	expires := time.Now().UTC().Add(time.Hour)
	isCurrent := true
	tokenType := api.Bearer
	session := api.Session{
		Id:          id,
		AccessToken: token,
		TokenType:   tokenType,
		ExpiresAt:   expires,
		IsCurrent:   isCurrent,
	}
	s.sessions[token] = &sessionRecord{session: session, user: user.username}

	var rememberValue string
	if remember {
		rememberValue = randomToken()
		s.rememberTokens[rememberValue] = token
	}
	return session, rememberValue, nil
}

func extendRequested(v *bool) bool {
	return v != nil && *v
}

func randomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("auth: rand: %v", err))
	}
	return hex.EncodeToString(buf)
}

func newUUID() openapi_types.UUID {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("auth: uuid rand: %v", err))
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return openapi_types.UUID(buf)
}

func strPtr(s string) *string { return &s }
