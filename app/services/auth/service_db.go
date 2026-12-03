package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// NewDBService returns a Service backed by PostgreSQL.
func NewDBService(db *store.DB) *Service {
	return &Service{db: db}
}

// dbLogin authenticates against the users table using argon2id.
func (s *Service) dbLogin(req api.LoginRequest) (api.LoginResult, *port.LoginSideEffect, error) {
	ctx := context.Background()
	q := s.db.Q()

	row, err := q.GetUserByAlias(ctx, req.Username)
	if err != nil {
		audit.AuthLoginFailed(ctx)
		return api.LoginResult{}, nil, ErrInvalidCredentials
	}

	if err := store.VerifyPassword(req.Password, row.PasswordHash); err != nil {
		audit.AuthLoginFailed(ctx)
		return api.LoginResult{}, nil, ErrInvalidCredentials
	}

	if row.LockedUntil.Valid && row.LockedUntil.Time.After(time.Now()) {
		return api.LoginResult{}, nil, ErrAccountLocked
	}

	switch row.AccountKind {
	case "locked":
		return api.LoginResult{}, nil, ErrAccountLocked

	case "second_factor":
		enrolledKinds, err := q.ListTwoFactorKindsByUserID(ctx, row.ID)
		if err != nil || len(enrolledKinds) == 0 {
			// Data inconsistency: second_factor with no devices. Deny rather than bypass.
			return api.LoginResult{}, nil, ErrInvalidCredentials
		}
		challengeID := uuid.New()
		challengeNow := time.Now().UTC()
		_, err = q.CreateChallenge(ctx, gen.CreateChallengeParams{
			ID:        challengeID,
			UserID:    row.ID,
			Methods:   store.JSONStringSlice(enrolledKinds),
			CreatedAt: challengeNow,
			ExpiresAt: challengeNow.Add(5 * time.Minute),
		})
		if err != nil {
			return api.LoginResult{}, nil, fmt.Errorf("auth: create challenge: %w", err)
		}
		apiChID := openapi_types.UUID(challengeID)
		challenge := &api.SecondFactorChallenge{
			ChallengeId: apiChID,
		}
		for _, k := range enrolledKinds {
			switch k {
			case "totp":
				challenge.Methods = append(challenge.Methods, api.SecondFactorChallengeMethodsTotp)
			case "passkey":
				challenge.Methods = append(challenge.Methods, api.SecondFactorChallengeMethodsPasskey)
			}
		}
		for _, k := range enrolledKinds {
			if k == "passkey" {
				if passkeyOpts, err := beginPasskeyLoginChallenge(ctx, q, row.ID, row.Alias, challengeID); err == nil {
					challenge.PasskeyOptions = passkeyOpts
				}
				break
			}
		}
		return api.LoginResult{
			Status:    api.SecondFactorRequired,
			Challenge: challenge,
		}, nil, nil

	case "forced_reset":
		tokenPlain := dbRandomToken()
		tokenHash := hex.EncodeToString([]byte(tokenPlain))
		resetNow := time.Now().UTC()
		if err := q.CreateResetToken(ctx, gen.CreateResetTokenParams{
			TokenHash: tokenHash,
			UserID:    row.ID,
			CreatedAt: resetNow,
			ExpiresAt: resetNow.Add(time.Hour),
		}); err != nil {
			return api.LoginResult{}, nil, fmt.Errorf("auth: create reset token: %w", err)
		}
		required := true
		return api.LoginResult{
			Status:                api.PasswordResetRequired,
			PasswordResetRequired: &required,
			ResetToken:            &tokenPlain,
		}, nil, nil

	default:
		sess, remember, err := s.dbCreateSession(ctx, q, row.ID, extendRequested(req.Extend30Days))
		if err != nil {
			return api.LoginResult{}, nil, err
		}
		var fx *port.LoginSideEffect
		if remember != "" {
			fx = &port.LoginSideEffect{RememberCookie: remember}
		}
		audit.AuthLoginSuccess(ctx, row.Alias, sess.Id.String())
		return api.LoginResult{Status: api.Authenticated, Session: &sess}, fx, nil
	}
}

func (s *Service) dbResolveBearer(accessToken string) (string, bool, openapi_types.UUID, error) {
	ctx := context.Background()
	q := s.db.Q()

	now := time.Now()
	if uid, sid, err := ParseAccessToken(accessToken); err == nil {
		sess, err := q.GetSessionByID(ctx, gen.GetSessionByIDParams{ID: sid, Now: now})
		if err == nil && sess.UserID == uid {
			user, err := q.GetUserByID(ctx, uid)
			if err != nil {
				return "", false, openapi_types.UUID{}, ErrUnauthorized
			}
			return user.Alias, bool(user.IsAdmin), openapi_types.UUID(user.ID), nil
		}
		// JWT sid may not match DB row for legacy sessions — fall through to token lookup.
	}

	sess, err := q.GetSessionByToken(ctx, gen.GetSessionByTokenParams{AccessToken: accessToken, Now: now})
	if err != nil {
		return "", false, openapi_types.UUID{}, ErrUnauthorized
	}
	user, err := q.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return "", false, openapi_types.UUID{}, ErrUnauthorized
	}

	apiID := openapi_types.UUID(user.ID)
	return user.Alias, bool(user.IsAdmin), apiID, nil
}

func (s *Service) dbMe(accessToken string) (api.MeResponse, error) {
	ctx := context.Background()
	q := s.db.Q()

	sess, err := q.GetSessionByToken(ctx, gen.GetSessionByTokenParams{AccessToken: accessToken, Now: time.Now()})
	if err != nil {
		return api.MeResponse{}, ErrUnauthorized
	}
	user, err := q.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return api.MeResponse{}, ErrUnauthorized
	}

	roles, err := q.GetUserRoles(ctx, user.ID)
	if err != nil {
		return api.MeResponse{}, fmt.Errorf("auth: get roles: %w", err)
	}

	apiProfile := dbUserToProfile(user, roles)
	apiRoles := dbRolesToAPI(roles)

	apiSess := dbSessionToAPI(sess, true)

	return api.MeResponse{
		User:    apiProfile,
		Roles:   apiRoles,
		IsAdmin: bool(user.IsAdmin),
		Session: &apiSess,
	}, nil
}

func (s *Service) dbLogout(accessToken, rememberToken string) {
	ctx := context.Background()
	q := s.db.Q()
	var userID uuid.UUID
	var alias string
	var sessionID uuid.UUID
	if accessToken != "" {
		sess, err := q.GetSessionByToken(ctx, gen.GetSessionByTokenParams{AccessToken: accessToken, Now: time.Now()})
		if err == nil {
			userID = sess.UserID
			sessionID = sess.ID
			if u, err2 := q.GetUserByID(ctx, userID); err2 == nil {
				alias = u.Alias
			}
		}
	}
	if userID != uuid.Nil {
		audit.AuthLogout(ctx, alias, sessionID.String())
		_ = q.DeleteUserSessions(ctx, userID)
	} else if accessToken != "" {
		_ = q.DeleteSession(ctx, accessToken)
	}
	if rememberToken != "" {
		_ = q.DeleteRefreshToken(ctx, rememberToken)
	}
}

func (s *Service) dbRefreshSession(rememberToken string) (api.Session, string, error) {
	ctx := context.Background()
	q := s.db.Q()

	rt, err := q.GetRefreshToken(ctx, rememberToken)
	if err != nil {
		return api.Session{}, "", ErrUnauthorized
	}

	sess, err := q.GetSessionByID(ctx, gen.GetSessionByIDParams{ID: rt.SessionID, Now: time.Now()})
	if err != nil {
		_ = q.DeleteRefreshToken(ctx, rememberToken)
		return api.Session{}, "", ErrUnauthorized
	}

	user, err := q.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return api.Session{}, "", ErrUnauthorized
	}

	// Rotate: delete old session + refresh token, create new.
	_ = q.DeleteSession(ctx, sess.AccessToken)
	_ = q.DeleteRefreshToken(ctx, rememberToken)

	newSess, newRemember, err := s.dbCreateSession(ctx, q, user.ID, true)
	if err != nil {
		return api.Session{}, "", err
	}
	return newSess, newRemember, nil
}

func (s *Service) dbSubmitSecondFactor(req api.SecondFactorRequest) (api.LoginResult, error) {
	ctx := context.Background()
	q := s.db.Q()

	challengeID := uuid.UUID(req.ChallengeId)
	ch, err := q.GetChallenge(ctx, gen.GetChallengeParams{ID: challengeID, Now: time.Now()})
	if err != nil {
		return api.LoginResult{}, ErrInvalidCredentials
	}

	if req.Method == api.SecondFactorRequestMethodTotp && req.TotpCode != nil {
		if !s.dbValidateTotp(ctx, q, ch.UserID, *req.TotpCode) {
			return api.LoginResult{}, s.dbAuthFailure(ctx, q, ch.UserID)
		}
	} else if req.Method == api.SecondFactorRequestMethodPasskey {
		user, err := q.GetUserByID(ctx, ch.UserID)
		if err != nil {
			return api.LoginResult{}, s.dbAuthFailure(ctx, q, ch.UserID)
		}
		if !validatePasskeyLogin(ctx, q, ch.UserID, user.Alias, challengeID, req.PasskeyAssertion) {
			return api.LoginResult{}, s.dbAuthFailure(ctx, q, ch.UserID)
		}
	} else {
		return api.LoginResult{}, s.dbAuthFailure(ctx, q, ch.UserID)
	}

	_ = q.DeleteChallenge(ctx, challengeID)
	s.dbResetAuthFailures(ctx, q, ch.UserID)

	user, err := q.GetUserByID(ctx, ch.UserID)
	if err != nil {
		return api.LoginResult{}, err
	}

	sess, _, err := s.dbCreateSession(ctx, q, ch.UserID, false)
	if err != nil {
		return api.LoginResult{}, err
	}
	audit.AuthSecondFactorOK(ctx, user.Alias)
	return api.LoginResult{Status: api.Authenticated, Session: &sess}, nil
}

func (s *Service) dbForcedPasswordReset(req api.ForcedPasswordResetRequest) (api.Session, error) {
	ctx := context.Background()
	q := s.db.Q()

	rt, err := q.GetResetToken(ctx, gen.GetResetTokenParams{TokenHash: req.ResetToken, Now: time.Now()})
	if err != nil {
		return api.Session{}, ErrInvalidResetToken
	}
	if req.NewPassword != req.NewPasswordConfirm || req.NewPassword == "" {
		return api.Session{}, ErrPasswordPolicy
	}

	hash, err := store.HashPassword(req.NewPassword)
	if err != nil {
		return api.Session{}, fmt.Errorf("auth: hash password: %w", err)
	}

	resetNow := time.Now().UTC()
	_ = q.DeleteResetToken(ctx, req.ResetToken)
	_ = q.AdminSetUserPasswordHash(ctx, gen.AdminSetUserPasswordHashParams{ID: rt.UserID, PasswordHash: hash, RequirePasswordChange: false, UpdatedAt: resetNow})
	_ = q.UpdateUserAccountKind(ctx, gen.UpdateUserAccountKindParams{ID: rt.UserID, AccountKind: "normal", UpdatedAt: resetNow})

	sess, _, err := s.dbCreateSession(ctx, q, rt.UserID, false)
	if err == nil {
		alias := ""
		if u, e := q.GetUserByID(ctx, rt.UserID); e == nil {
			alias = u.Alias
		}
		audit.AuthPasswordResetComplete(ctx, alias)
	}
	return sess, err
}

func (s *Service) dbUpdatePassword(username, newPassword string) error {
	ctx := context.Background()
	q := s.db.Q()

	user, err := q.GetUserByAlias(ctx, username)
	if err != nil {
		return ErrUnauthorized
	}
	hash, err := store.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("auth: hash password: %w", err)
	}
	return q.UpdateUserPasswordHash(ctx, gen.UpdateUserPasswordHashParams{
		ID:           user.ID,
		PasswordHash: hash,
		UpdatedAt:    time.Now().UTC(),
	})
}

func (s *Service) dbCreateSession(ctx context.Context, q gen.Querier, userID uuid.UUID, remember bool) (api.Session, string, error) {
	expires := time.Now().UTC().Add(time.Hour)
	sessionID := uuid.New()

	roles, _ := q.GetUserRoles(ctx, userID)
	roleKeys := make([]string, 0, len(roles))
	for _, r := range roles {
		roleKeys = append(roleKeys, r.ID)
	}

	token, err := SignAccessToken(userID, sessionID, roleKeys, expires)
	if err != nil {
		return api.Session{}, "", fmt.Errorf("auth: sign token: %w", err)
	}

	sessNow := time.Now().UTC()
	sess, err := q.CreateSession(ctx, gen.CreateSessionParams{
		ID:          sessionID,
		UserID:      userID,
		AccessToken: token,
		ExpiresAt:   expires,
		CreatedAt:   sessNow,
		LastActive:  sessNow,
	})
	if err != nil {
		return api.Session{}, "", fmt.Errorf("auth: create session: %w", err)
	}
	s.dbResetAuthFailures(ctx, q, userID)

	apiSess := dbSessionToAPI(sess, true)

	var rememberValue string
	if remember {
		rememberValue = dbRandomToken()
		_ = q.CreateRefreshToken(ctx, gen.CreateRefreshTokenParams{
			TokenHash: rememberValue,
			SessionID: sess.ID,
			CreatedAt: time.Now().UTC(),
		})
	}
	return apiSess, rememberValue, nil
}

func dbSessionToAPI(sess gen.Session, isCurrent bool) api.Session {
	apiID := openapi_types.UUID(sess.ID)
	tokenType := api.Bearer
	return api.Session{
		Id:           apiID,
		AccessToken:  sess.AccessToken,
		TokenType:    tokenType,
		ExpiresAt:    sess.ExpiresAt,
		IsCurrent:    isCurrent,
		CreatedAt:    &sess.CreatedAt,
		LastActiveAt: &sess.LastActive,
	}
}

func dbUserToProfile(user gen.User, roles []gen.Role) api.Profile {
	apiID := openapi_types.UUID(user.ID)
	p := api.Profile{
		Id:    apiID,
		Alias: user.Alias,
		Roles: dbRolesToAPI(roles),
	}
	if user.FirstName.Valid {
		p.FirstName = &user.FirstName.String
	}
	if user.LastName.Valid {
		p.LastName = &user.LastName.String
	}
	if user.Email.Valid {
		e := openapi_types.Email(user.Email.String)
		p.Email = &e
	}
	if user.PhotoUrl.Valid {
		p.PhotoUrl = &user.PhotoUrl.String
	}
	return p
}

func dbRolesToAPI(rows []gen.Role) []api.Role {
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

func dbRandomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("auth db: rand: %v", err))
	}
	return hex.EncodeToString(buf)
}
