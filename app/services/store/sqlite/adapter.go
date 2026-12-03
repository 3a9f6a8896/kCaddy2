// Package sqlite provides a gen.Querier adapter over gensqlite.Queries.
// All Params and result structs have identical field layouts between the two
// packages, so struct conversion (gen.T(sq.T{})) compiles without field mapping.
// The only exception: five COUNT queries return int64 in SQLite vs int32 in PG;
// those methods cast explicitly.
package sqlite

import (
	"context"
	"database/sql"
	"time"

	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	sq "github.com/3a9f6a8896/kcaddy2/app/services/store/gensqlite"
	"github.com/google/uuid"
)

// Adapter wraps gensqlite.Queries and satisfies gen.Querier.
type Adapter struct{ q *sq.Queries }

func NewAdapter(q *sq.Queries) *Adapter { return &Adapter{q: q} }

// sqGetWeblogRowToGen converts sq.GetWeblogRow → gen.GetWeblogRow.
func sqGetWeblogRowToGen(r sq.GetWeblogRow) gen.GetWeblogRow {
	return gen.GetWeblogRow{
		ID: r.ID, Method: r.Method, Path: r.Path,
		StatusCode: nullInt64ToInt32(r.StatusCode), DurationMs: nullInt64ToInt32(r.DurationMs),
		Ip: r.Ip, RequestHeaders: r.RequestHeaders,
		UserID: r.UserID, UserAlias: r.UserAlias, SessionID: r.SessionID,
		SessionLabel: r.SessionLabel, Authenticated: r.Authenticated, OccurredAt: r.OccurredAt,
	}
}

// sqInsertWeblogRowToGen converts sq.InsertWeblogRow → gen.InsertWeblogRow.
func sqInsertWeblogRowToGen(r sq.InsertWeblogRow) gen.InsertWeblogRow {
	return gen.InsertWeblogRow{
		ID: r.ID, Method: r.Method, Path: r.Path,
		StatusCode: nullInt64ToInt32(r.StatusCode), DurationMs: nullInt64ToInt32(r.DurationMs),
		Ip: r.Ip, RequestHeaders: r.RequestHeaders,
		UserID: r.UserID, UserAlias: r.UserAlias, SessionID: r.SessionID,
		SessionLabel: r.SessionLabel, Authenticated: r.Authenticated, OccurredAt: r.OccurredAt,
	}
}

// sqUserToGen converts gensqlite.User to gen.User, casting FailedAttempts int64→int32.
func sqUserToGen(u sq.User) gen.User {
	return gen.User{
		ID:                    u.ID,
		Alias:                 u.Alias,
		PasswordHash:          u.PasswordHash,
		FirstName:             u.FirstName,
		LastName:              u.LastName,
		Email:                 u.Email,
		PhotoUrl:              u.PhotoUrl,
		FailedAttempts:        int32(u.FailedAttempts),
		LockedUntil:           u.LockedUntil,
		RequirePasswordChange: u.RequirePasswordChange,
		AccountKind:           u.AccountKind,
		IsAdmin:               u.IsAdmin,
		CreatedAt:             u.CreatedAt,
		UpdatedAt:             u.UpdatedAt,
		DeletedAt:             u.DeletedAt,
	}
}

func convertSlice[S, T any](src []S, fn func(S) T) []T {
	out := make([]T, len(src))
	for i, s := range src {
		out[i] = fn(s)
	}
	return out
}

// nullStringToIface converts sql.NullString → interface{} for sqlc.narg params in SQLite.
func nullStringToIface(n sql.NullString) interface{} {
	if n.Valid {
		return n.String
	}
	return nil
}

// sqliteTimeLayout is the format modernc writes TIMESTAMP columns when _time_format=sqlite.
const sqliteTimeLayout = "2006-01-02 15:04:05.999999999-07:00"

// cursorTimeToIface converts a NullString RFC3339 cursor timestamp to the format
// stored by the modernc SQLite driver. Keyset pagination uses TEXT comparison, so
// the cursor value must match the stored format exactly.
func cursorTimeToIface(n sql.NullString) interface{} {
	if !n.Valid {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, n.String)
	if err != nil {
		return n.String // pass as-is; comparison may not work but won't panic
	}
	return t.UTC().Format(sqliteTimeLayout)
}

func nullInt64ToInt32(n sql.NullInt64) sql.NullInt32 {
	return sql.NullInt32{Int32: int32(n.Int64), Valid: n.Valid}
}

func nullInt32ToInt64(n sql.NullInt32) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(n.Int32), Valid: n.Valid}
}

func sqSecurityToGen(r sq.SettingsSecurity) gen.SettingsSecurity {
	return gen.SettingsSecurity{
		ID:               r.ID,
		LockoutThreshold: int32(r.LockoutThreshold),
		RateLimitRps:     int32(r.RateLimitRps),
		PasswordPolicy:   r.PasswordPolicy,
		UpdatedAt:        r.UpdatedAt,
	}
}

func sqServerToGen(r sq.SettingsServer) gen.SettingsServer {
	return gen.SettingsServer{
		ID:          r.ID,
		HttpPort:    int32(r.HttpPort),
		Transport:   r.Transport,
		SslMode:     r.SslMode,
		RateLimit:   r.RateLimit,
		Certificate: r.Certificate,
		UpdatedAt:   r.UpdatedAt,
	}
}

// ── auth ──────────────────────────────────────────────────────────────────────

func (a *Adapter) AdminCreateUser(ctx context.Context, arg gen.AdminCreateUserParams) (gen.AdminCreateUserRow, error) {
	r, err := a.q.AdminCreateUser(ctx, sq.AdminCreateUserParams(arg))
	return gen.AdminCreateUserRow(r), err
}

func (a *Adapter) AdminGetUser(ctx context.Context, id uuid.UUID) (gen.AdminGetUserRow, error) {
	r, err := a.q.AdminGetUser(ctx, id)
	return gen.AdminGetUserRow(r), err
}

func (a *Adapter) AdminSetUserPasswordHash(ctx context.Context, arg gen.AdminSetUserPasswordHashParams) error {
	return a.q.AdminSetUserPasswordHash(ctx, sq.AdminSetUserPasswordHashParams{
		ID:                    arg.ID,
		PasswordHash:          arg.PasswordHash,
		RequirePasswordChange: arg.RequirePasswordChange,
		UpdatedAt:             arg.UpdatedAt,
	})
}

func (a *Adapter) AdminSoftDeleteUser(ctx context.Context, arg gen.AdminSoftDeleteUserParams) error {
	return a.q.AdminSoftDeleteUser(ctx, sq.AdminSoftDeleteUserParams{
		ID:        arg.ID,
		DeletedAt: arg.DeletedAt,
		UpdatedAt: arg.UpdatedAt,
	})
}

func (a *Adapter) AdminUpdateUser(ctx context.Context, arg gen.AdminUpdateUserParams) (gen.AdminUpdateUserRow, error) {
	r, err := a.q.AdminUpdateUser(ctx, sq.AdminUpdateUserParams{
		ID:        arg.ID,
		Alias:     arg.Alias,
		FirstName: arg.FirstName,
		LastName:  arg.LastName,
		Email:     arg.Email,
		PhotoUrl:  arg.PhotoUrl,
		UpdatedAt: arg.UpdatedAt,
	})
	return gen.AdminUpdateUserRow(r), err
}

func (a *Adapter) CreateApiKey(ctx context.Context, arg gen.CreateApiKeyParams) error {
	return a.q.CreateApiKey(ctx, sq.CreateApiKeyParams(arg))
}

func (a *Adapter) CreateChallenge(ctx context.Context, arg gen.CreateChallengeParams) (gen.AuthChallenge, error) {
	r, err := a.q.CreateChallenge(ctx, sq.CreateChallengeParams(arg))
	return gen.AuthChallenge(r), err
}

func (a *Adapter) CreateClientRefreshToken(ctx context.Context, arg gen.CreateClientRefreshTokenParams) error {
	return a.q.CreateClientRefreshToken(ctx, sq.CreateClientRefreshTokenParams(arg))
}

func (a *Adapter) CreateRefreshToken(ctx context.Context, arg gen.CreateRefreshTokenParams) error {
	return a.q.CreateRefreshToken(ctx, sq.CreateRefreshTokenParams(arg))
}

func (a *Adapter) CreateResetToken(ctx context.Context, arg gen.CreateResetTokenParams) error {
	return a.q.CreateResetToken(ctx, sq.CreateResetTokenParams(arg))
}

func (a *Adapter) CreateSession(ctx context.Context, arg gen.CreateSessionParams) (gen.Session, error) {
	r, err := a.q.CreateSession(ctx, sq.CreateSessionParams(arg))
	return gen.Session(r), err
}

func (a *Adapter) CreateUser(ctx context.Context, arg gen.CreateUserParams) (gen.User, error) {
	r, err := a.q.CreateUser(ctx, sq.CreateUserParams(arg))
	return sqUserToGen(r), err
}

func (a *Adapter) DeleteChallenge(ctx context.Context, id uuid.UUID) error {
	return a.q.DeleteChallenge(ctx, id)
}

func (a *Adapter) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	return a.q.DeleteRefreshToken(ctx, tokenHash)
}

func (a *Adapter) DeleteResetToken(ctx context.Context, tokenHash string) error {
	return a.q.DeleteResetToken(ctx, tokenHash)
}

func (a *Adapter) DeleteSession(ctx context.Context, accessToken string) error {
	return a.q.DeleteSession(ctx, accessToken)
}

func (a *Adapter) DeleteUserSessions(ctx context.Context, userID uuid.UUID) error {
	return a.q.DeleteUserSessions(ctx, userID)
}

func (a *Adapter) GetApiKeyByID(ctx context.Context, arg gen.GetApiKeyByIDParams) (gen.ApiKey, error) {
	r, err := a.q.GetApiKeyByID(ctx, sq.GetApiKeyByIDParams(arg))
	return gen.ApiKey(r), err
}

func (a *Adapter) GetApiKeysByPrefix(ctx context.Context, arg gen.GetApiKeysByPrefixParams) ([]gen.ApiKey, error) {
	rows, err := a.q.GetApiKeysByPrefix(ctx, sq.GetApiKeysByPrefixParams(arg))
	if err != nil {
		return nil, err
	}
	return convertSlice(rows, func(r sq.ApiKey) gen.ApiKey { return gen.ApiKey(r) }), nil
}

func (a *Adapter) GetApiKeysByUserID(ctx context.Context, userID uuid.UUID) ([]gen.ApiKey, error) {
	rows, err := a.q.GetApiKeysByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return convertSlice(rows, func(r sq.ApiKey) gen.ApiKey { return gen.ApiKey(r) }), nil
}

func (a *Adapter) GetChallenge(ctx context.Context, arg gen.GetChallengeParams) (gen.AuthChallenge, error) {
	r, err := a.q.GetChallenge(ctx, sq.GetChallengeParams{ID: arg.ID, ExpiresAt: arg.Now})
	return gen.AuthChallenge(r), err
}

func (a *Adapter) GetPasswordHashByAlias(ctx context.Context, alias string) (string, error) {
	return a.q.GetPasswordHashByAlias(ctx, alias)
}

func (a *Adapter) GetRefreshToken(ctx context.Context, tokenHash string) (gen.RefreshToken, error) {
	r, err := a.q.GetRefreshToken(ctx, tokenHash)
	return gen.RefreshToken(r), err
}

func (a *Adapter) GetResetToken(ctx context.Context, arg gen.GetResetTokenParams) (gen.PasswordResetToken, error) {
	r, err := a.q.GetResetToken(ctx, sq.GetResetTokenParams{TokenHash: arg.TokenHash, ExpiresAt: arg.Now})
	return gen.PasswordResetToken(r), err
}

func (a *Adapter) GetSessionByID(ctx context.Context, arg gen.GetSessionByIDParams) (gen.Session, error) {
	r, err := a.q.GetSessionByID(ctx, sq.GetSessionByIDParams{ID: arg.ID, ExpiresAt: arg.Now})
	return gen.Session(r), err
}

func (a *Adapter) GetSessionByToken(ctx context.Context, arg gen.GetSessionByTokenParams) (gen.Session, error) {
	r, err := a.q.GetSessionByToken(ctx, sq.GetSessionByTokenParams{AccessToken: arg.AccessToken, ExpiresAt: arg.Now})
	return gen.Session(r), err
}

func (a *Adapter) GetUserByAlias(ctx context.Context, alias string) (gen.User, error) {
	r, err := a.q.GetUserByAlias(ctx, alias)
	return sqUserToGen(r), err
}

func (a *Adapter) GetUserByID(ctx context.Context, id uuid.UUID) (gen.User, error) {
	r, err := a.q.GetUserByID(ctx, id)
	return sqUserToGen(r), err
}

func (a *Adapter) GetUserRoles(ctx context.Context, userID uuid.UUID) ([]gen.Role, error) {
	rows, err := a.q.GetUserRoles(ctx, userID)
	return convertSlice(rows, func(r sq.Role) gen.Role { return gen.Role(r) }), err
}

func (a *Adapter) IncrementUserFailedAttempts(ctx context.Context, arg gen.IncrementUserFailedAttemptsParams) (gen.IncrementUserFailedAttemptsRow, error) {
	r, err := a.q.IncrementUserFailedAttempts(ctx, sq.IncrementUserFailedAttemptsParams{
		ID:             arg.ID,
		FailedAttempts: int64(arg.FailedAttempts),
		LockedUntil:    arg.LockedUntilValue,
		UpdatedAt:      arg.UpdatedAt,
	})
	return gen.IncrementUserFailedAttemptsRow{
		FailedAttempts: int32(r.FailedAttempts),
		LockedUntil:    r.LockedUntil,
	}, err
}

func (a *Adapter) ListPasskeyDevicesByUserID(ctx context.Context, userID uuid.UUID) ([]gen.ListPasskeyDevicesByUserIDRow, error) {
	rows, err := a.q.ListPasskeyDevicesByUserID(ctx, userID)
	return convertSlice(rows, func(r sq.ListPasskeyDevicesByUserIDRow) gen.ListPasskeyDevicesByUserIDRow {
		return gen.ListPasskeyDevicesByUserIDRow(r)
	}), err
}

func (a *Adapter) ListTwoFactorKindsByUserID(ctx context.Context, userID uuid.UUID) ([]string, error) {
	return a.q.ListTwoFactorKindsByUserID(ctx, userID)
}

func (a *Adapter) MarkRefreshTokenRevoked(ctx context.Context, tokenHash string) error {
	return a.q.MarkRefreshTokenRevoked(ctx, tokenHash)
}

func (a *Adapter) ResetUserFailedAttempts(ctx context.Context, arg gen.ResetUserFailedAttemptsParams) error {
	return a.q.ResetUserFailedAttempts(ctx, sq.ResetUserFailedAttemptsParams{
		ID:        arg.ID,
		UpdatedAt: arg.UpdatedAt,
	})
}

func (a *Adapter) RevokeApiKey(ctx context.Context, arg gen.RevokeApiKeyParams) error {
	return a.q.RevokeApiKey(ctx, sq.RevokeApiKeyParams{
		RevokedAt: arg.RevokedAt,
		ID:        arg.ID,
		UserID:    arg.UserID,
	})
}

func (a *Adapter) RevokeTokenFamily(ctx context.Context, family sql.NullString) error {
	return a.q.RevokeTokenFamily(ctx, family)
}

func (a *Adapter) TouchApiKeyLastUsed(ctx context.Context, arg gen.TouchApiKeyLastUsedParams) error {
	return a.q.TouchApiKeyLastUsed(ctx, sq.TouchApiKeyLastUsedParams{
		LastUsedAt: arg.LastUsedAt,
		ID:         arg.ID,
	})
}

func (a *Adapter) UpdateUserAccountKind(ctx context.Context, arg gen.UpdateUserAccountKindParams) error {
	return a.q.UpdateUserAccountKind(ctx, sq.UpdateUserAccountKindParams{
		ID:          arg.ID,
		AccountKind: arg.AccountKind,
		UpdatedAt:   arg.UpdatedAt,
	})
}

func (a *Adapter) UpdateUserPasswordHash(ctx context.Context, arg gen.UpdateUserPasswordHashParams) error {
	return a.q.UpdateUserPasswordHash(ctx, sq.UpdateUserPasswordHashParams{
		ID:           arg.ID,
		PasswordHash: arg.PasswordHash,
		UpdatedAt:    arg.UpdatedAt,
	})
}

func (a *Adapter) UpsertUserRole(ctx context.Context, arg gen.UpsertUserRoleParams) error {
	return a.q.UpsertUserRole(ctx, sq.UpsertUserRoleParams(arg))
}

// ── engagement ────────────────────────────────────────────────────────────────

func (a *Adapter) CreateEngagement(ctx context.Context, arg gen.CreateEngagementParams) (gen.CreateEngagementRow, error) {
	r, err := a.q.CreateEngagement(ctx, sq.CreateEngagementParams(arg))
	return gen.CreateEngagementRow(r), err
}

func (a *Adapter) GetEngagement(ctx context.Context, id uuid.UUID) (gen.GetEngagementRow, error) {
	r, err := a.q.GetEngagement(ctx, id)
	return gen.GetEngagementRow(r), err
}

func (a *Adapter) GetEngagementByAlias(ctx context.Context, alias string) (gen.GetEngagementByAliasRow, error) {
	r, err := a.q.GetEngagementByAlias(ctx, alias)
	return gen.GetEngagementByAliasRow(r), err
}

func (a *Adapter) ListEngagements(ctx context.Context) ([]gen.ListEngagementsRow, error) {
	rows, err := a.q.ListEngagements(ctx)
	return convertSlice(rows, func(r sq.ListEngagementsRow) gen.ListEngagementsRow { return gen.ListEngagementsRow(r) }), err
}

func (a *Adapter) ListEngagementsForBackup(ctx context.Context) ([]gen.ListEngagementsForBackupRow, error) {
	rows, err := a.q.ListEngagementsForBackup(ctx)
	return convertSlice(rows, func(r sq.ListEngagementsForBackupRow) gen.ListEngagementsForBackupRow {
		return gen.ListEngagementsForBackupRow(r)
	}), err
}

func (a *Adapter) ListEngagementMembers(ctx context.Context, engagementID uuid.UUID) ([]gen.ListEngagementMembersRow, error) {
	rows, err := a.q.ListEngagementMembers(ctx, engagementID)
	return convertSlice(rows, func(r sq.ListEngagementMembersRow) gen.ListEngagementMembersRow {
		return gen.ListEngagementMembersRow(r)
	}), err
}

func (a *Adapter) RemoveEngagementMember(ctx context.Context, arg gen.RemoveEngagementMemberParams) error {
	return a.q.RemoveEngagementMember(ctx, sq.RemoveEngagementMemberParams(arg))
}

func (a *Adapter) SoftDeleteEngagement(ctx context.Context, arg gen.SoftDeleteEngagementParams) error {
	return a.q.SoftDeleteEngagement(ctx, sq.SoftDeleteEngagementParams{
		ID:        arg.ID,
		DeletedAt: arg.DeletedAt,
		UpdatedAt: arg.UpdatedAt,
	})
}

func (a *Adapter) SoftDeleteEngagements(ctx context.Context, arg gen.SoftDeleteEngagementsParams) error {
	return a.q.SoftDeleteEngagements(ctx, sq.SoftDeleteEngagementsParams{
		DeletedAt: arg.DeletedAt,
		UpdatedAt: arg.UpdatedAt,
		JsonEach:  interface{}(arg.IdsJson),
	})
}

func (a *Adapter) UpdateEngagement(ctx context.Context, arg gen.UpdateEngagementParams) (gen.UpdateEngagementRow, error) {
	r, err := a.q.UpdateEngagement(ctx, sq.UpdateEngagementParams{
		ID:              arg.ID,
		Name:            arg.Name,
		Alias:           arg.Alias,
		Active:          arg.Active,
		CustomerName:    arg.CustomerName,
		PhysicalAddress: arg.PhysicalAddress,
		ContactName:     arg.ContactName,
		ContactEmail:    arg.ContactEmail,
		ContactPhone:    arg.ContactPhone,
		Description:     arg.Description,
		UpdatedAt:       arg.UpdatedAt,
	})
	return gen.UpdateEngagementRow(r), err
}

func (a *Adapter) UpsertBackupEngagement(ctx context.Context, arg gen.UpsertBackupEngagementParams) error {
	return a.q.UpsertBackupEngagement(ctx, sq.UpsertBackupEngagementParams(arg))
}

func (a *Adapter) UpsertEngagementMember(ctx context.Context, arg gen.UpsertEngagementMemberParams) error {
	return a.q.UpsertEngagementMember(ctx, sq.UpsertEngagementMemberParams(arg))
}

// ── logs / events / webhooks / weblogs ────────────────────────────────────────

func (a *Adapter) CountEventsSince(ctx context.Context, occurredAt time.Time) (int32, error) {
	n, err := a.q.CountEventsSince(ctx, occurredAt)
	return int32(n), err
}

func (a *Adapter) CountEventsTotal(ctx context.Context) (int32, error) {
	n, err := a.q.CountEventsTotal(ctx)
	return int32(n), err
}

func (a *Adapter) CountWebhooksActive(ctx context.Context) (int32, error) {
	n, err := a.q.CountWebhooksActive(ctx)
	return int32(n), err
}

func (a *Adapter) CountWeblogsSince(ctx context.Context, occurredAt time.Time) (int32, error) {
	n, err := a.q.CountWeblogsSince(ctx, occurredAt)
	return int32(n), err
}

func (a *Adapter) CountWeblogsTotal(ctx context.Context) (int32, error) {
	n, err := a.q.CountWeblogsTotal(ctx)
	return int32(n), err
}

func (a *Adapter) GetEvent(ctx context.Context, id uuid.UUID) (gen.GetEventRow, error) {
	r, err := a.q.GetEvent(ctx, id)
	return gen.GetEventRow(r), err
}

func (a *Adapter) GetTabSeen(ctx context.Context, arg gen.GetTabSeenParams) (time.Time, error) {
	return a.q.GetTabSeen(ctx, sq.GetTabSeenParams(arg))
}

func (a *Adapter) GetWebhook(ctx context.Context, id uuid.UUID) (gen.GetWebhookRow, error) {
	r, err := a.q.GetWebhook(ctx, id)
	return gen.GetWebhookRow(r), err
}

func (a *Adapter) GetWeblog(ctx context.Context, id uuid.UUID) (gen.GetWeblogRow, error) {
	r, err := a.q.GetWeblog(ctx, id)
	return sqGetWeblogRowToGen(r), err
}

func (a *Adapter) InsertEvent(ctx context.Context, arg gen.InsertEventParams) (gen.InsertEventRow, error) {
	r, err := a.q.InsertEvent(ctx, sq.InsertEventParams(arg))
	return gen.InsertEventRow(r), err
}

func (a *Adapter) InsertEventSuppression(ctx context.Context, arg gen.InsertEventSuppressionParams) error {
	return a.q.InsertEventSuppression(ctx, sq.InsertEventSuppressionParams{
		EventID:   arg.EventID,
		DeletedAt: arg.DeletedAt,
		DeletedBy: arg.DeletedBy,
	})
}

func (a *Adapter) InsertEventSuppressions(ctx context.Context, arg gen.InsertEventSuppressionsParams) error {
	return a.q.InsertEventSuppressions(ctx, sq.InsertEventSuppressionsParams{
		DeletedAt: arg.DeletedAt,
		DeletedBy: arg.DeletedBy,
		JsonEach:  interface{}(arg.IdsJson),
	})
}

func (a *Adapter) InsertWeblog(ctx context.Context, arg gen.InsertWeblogParams) (gen.InsertWeblogRow, error) {
	r, err := a.q.InsertWeblog(ctx, sq.InsertWeblogParams{
		ID:             arg.ID,
		Method:         arg.Method,
		Path:           arg.Path,
		StatusCode:     nullInt32ToInt64(arg.StatusCode),
		DurationMs:     nullInt32ToInt64(arg.DurationMs),
		Ip:             arg.Ip,
		RequestHeaders: arg.RequestHeaders,
		UserID:         arg.UserID,
		UserAlias:      arg.UserAlias,
		SessionID:      arg.SessionID,
		SessionLabel:   arg.SessionLabel,
		Authenticated:  arg.Authenticated,
		OccurredAt:     arg.OccurredAt,
	})
	return sqInsertWeblogRowToGen(r), err
}

func (a *Adapter) ListEvents(ctx context.Context) ([]gen.ListEventsRow, error) {
	rows, err := a.q.ListEvents(ctx)
	return convertSlice(rows, func(r sq.ListEventsRow) gen.ListEventsRow { return gen.ListEventsRow(r) }), err
}

func (a *Adapter) ListEventsPage(ctx context.Context, arg gen.ListEventsPageParams) ([]gen.ListEventsPageRow, error) {
	rows, err := a.q.ListEventsPage(ctx, sq.ListEventsPageParams{
		CursorOccurredAt: cursorTimeToIface(arg.CursorOccurredAt),
		CursorID:         arg.CursorID,
		Filter:           nullStringToIface(arg.Filter),
		ActorUserIds:     arg.ActorUserIds,
		PageLimit:        int64(arg.PageLimit),
	})
	return convertSlice(rows, func(r sq.ListEventsPageRow) gen.ListEventsPageRow { return gen.ListEventsPageRow(r) }), err
}

func (a *Adapter) ListWebhooks(ctx context.Context) ([]gen.ListWebhooksRow, error) {
	rows, err := a.q.ListWebhooks(ctx)
	return convertSlice(rows, func(r sq.ListWebhooksRow) gen.ListWebhooksRow { return gen.ListWebhooksRow(r) }), err
}

func (a *Adapter) ListWebhooksByCategory(ctx context.Context, eventCategory string) ([]gen.ListWebhooksByCategoryRow, error) {
	rows, err := a.q.ListWebhooksByCategory(ctx, eventCategory)
	return convertSlice(rows, func(r sq.ListWebhooksByCategoryRow) gen.ListWebhooksByCategoryRow {
		return gen.ListWebhooksByCategoryRow(r)
	}), err
}

func (a *Adapter) ListWeblogs(ctx context.Context) ([]gen.ListWeblogsRow, error) {
	rows, err := a.q.ListWeblogs(ctx)
	return convertSlice(rows, func(r sq.ListWeblogsRow) gen.ListWeblogsRow {
		return gen.ListWeblogsRow{
			ID: r.ID, Method: r.Method, Path: r.Path,
			StatusCode: nullInt64ToInt32(r.StatusCode), DurationMs: nullInt64ToInt32(r.DurationMs),
			Ip: r.Ip, RequestHeaders: r.RequestHeaders,
			UserID: r.UserID, UserAlias: r.UserAlias, SessionID: r.SessionID,
			SessionLabel: r.SessionLabel, Authenticated: r.Authenticated, OccurredAt: r.OccurredAt,
		}
	}), err
}

func (a *Adapter) ListWeblogsPage(ctx context.Context, arg gen.ListWeblogsPageParams) ([]gen.ListWeblogsPageRow, error) {
	rows, err := a.q.ListWeblogsPage(ctx, sq.ListWeblogsPageParams{
		CursorOccurredAt: cursorTimeToIface(arg.CursorOccurredAt),
		CursorID:         arg.CursorID,
		Filter:           nullStringToIface(arg.Filter),
		ActorUserIds:     arg.ActorUserIds,
		PageLimit:        int64(arg.PageLimit),
	})
	return convertSlice(rows, func(r sq.ListWeblogsPageRow) gen.ListWeblogsPageRow {
		return gen.ListWeblogsPageRow{
			ID: r.ID, Method: r.Method, Path: r.Path,
			StatusCode: nullInt64ToInt32(r.StatusCode), DurationMs: nullInt64ToInt32(r.DurationMs),
			Ip: r.Ip, RequestHeaders: r.RequestHeaders,
			UserID: r.UserID, UserAlias: r.UserAlias, SessionID: r.SessionID,
			SessionLabel: r.SessionLabel, Authenticated: r.Authenticated, OccurredAt: r.OccurredAt,
		}
	}), err
}

func (a *Adapter) CreateWebhook(ctx context.Context, arg gen.CreateWebhookParams) (gen.CreateWebhookRow, error) {
	r, err := a.q.CreateWebhook(ctx, sq.CreateWebhookParams(arg))
	return gen.CreateWebhookRow(r), err
}

func (a *Adapter) SoftDeleteWebhook(ctx context.Context, arg gen.SoftDeleteWebhookParams) error {
	return a.q.SoftDeleteWebhook(ctx, sq.SoftDeleteWebhookParams{
		ID:        arg.ID,
		DeletedAt: arg.DeletedAt,
	})
}

func (a *Adapter) SoftDeleteWeblog(ctx context.Context, arg gen.SoftDeleteWeblogParams) error {
	return a.q.SoftDeleteWeblog(ctx, sq.SoftDeleteWeblogParams{
		ID:        arg.ID,
		DeletedAt: arg.DeletedAt,
	})
}

func (a *Adapter) SoftDeleteWeblogs(ctx context.Context, arg gen.SoftDeleteWeblogsParams) error {
	return a.q.SoftDeleteWeblogs(ctx, sq.SoftDeleteWeblogsParams{
		DeletedAt: arg.DeletedAt,
		JsonEach:  interface{}(arg.IdsJson),
	})
}

func (a *Adapter) UpdateWebhook(ctx context.Context, arg gen.UpdateWebhookParams) (gen.UpdateWebhookRow, error) {
	r, err := a.q.UpdateWebhook(ctx, sq.UpdateWebhookParams{
		ID:            arg.ID,
		EventCategory: arg.EventCategory,
		TargetUrl:     arg.TargetUrl,
		Active:        arg.Active,
		UpdatedAt:     arg.UpdatedAt,
	})
	return gen.UpdateWebhookRow(r), err
}

func (a *Adapter) UpsertTabSeen(ctx context.Context, arg gen.UpsertTabSeenParams) error {
	return a.q.UpsertTabSeen(ctx, sq.UpsertTabSeenParams(arg))
}

// ── profile ───────────────────────────────────────────────────────────────────

func (a *Adapter) CreateTotpEnrollment(ctx context.Context, arg gen.CreateTotpEnrollmentParams) (gen.TotpEnrollment, error) {
	r, err := a.q.CreateTotpEnrollment(ctx, sq.CreateTotpEnrollmentParams{
		ID:        arg.ID,
		Secret:    arg.Secret,
		CreatedAt: arg.CreatedAt,
		ExpiresAt: arg.ExpiresAt,
		Alias:     arg.Alias,
	})
	return gen.TotpEnrollment(r), err
}

func (a *Adapter) CreateTwoFactorDevice(ctx context.Context, arg gen.CreateTwoFactorDeviceParams) (gen.CreateTwoFactorDeviceRow, error) {
	r, err := a.q.CreateTwoFactorDevice(ctx, sq.CreateTwoFactorDeviceParams{
		ID:        arg.ID,
		Kind:      arg.Kind,
		Label:     arg.Label,
		Blob:      arg.Blob,
		CreatedAt: arg.CreatedAt,
		Alias:     arg.Alias,
	})
	return gen.CreateTwoFactorDeviceRow(r), err
}

func (a *Adapter) DeleteAllSessionsByAlias(ctx context.Context, alias string) error {
	return a.q.DeleteAllSessionsByAlias(ctx, alias)
}

func (a *Adapter) DeleteNonCurrentSessionsByAlias(ctx context.Context, arg gen.DeleteNonCurrentSessionsByAliasParams) error {
	return a.q.DeleteNonCurrentSessionsByAlias(ctx, sq.DeleteNonCurrentSessionsByAliasParams(arg))
}

func (a *Adapter) DeleteProfileDevice(ctx context.Context, arg gen.DeleteProfileDeviceParams) error {
	return a.q.DeleteProfileDevice(ctx, sq.DeleteProfileDeviceParams(arg))
}

func (a *Adapter) DeleteSessionByIDAndAlias(ctx context.Context, arg gen.DeleteSessionByIDAndAliasParams) error {
	return a.q.DeleteSessionByIDAndAlias(ctx, sq.DeleteSessionByIDAndAliasParams(arg))
}

func (a *Adapter) DeleteTotpEnrollment(ctx context.Context, id uuid.UUID) error {
	return a.q.DeleteTotpEnrollment(ctx, id)
}

func (a *Adapter) DeleteTotpEnrollmentsByAlias(ctx context.Context, alias string) error {
	return a.q.DeleteTotpEnrollmentsByAlias(ctx, alias)
}

func (a *Adapter) GetActiveTotpEnrollmentByAlias(ctx context.Context, arg gen.GetActiveTotpEnrollmentByAliasParams) (gen.TotpEnrollment, error) {
	r, err := a.q.GetActiveTotpEnrollmentByAlias(ctx, sq.GetActiveTotpEnrollmentByAliasParams{Alias: arg.Alias, ExpiresAt: arg.Now})
	return gen.TotpEnrollment(r), err
}

func (a *Adapter) GetProfileByAlias(ctx context.Context, alias string) (gen.GetProfileByAliasRow, error) {
	r, err := a.q.GetProfileByAlias(ctx, alias)
	return gen.GetProfileByAliasRow(r), err
}

func (a *Adapter) GetSessionAccessTokenByIDAndAlias(ctx context.Context, arg gen.GetSessionAccessTokenByIDAndAliasParams) (string, error) {
	return a.q.GetSessionAccessTokenByIDAndAlias(ctx, sq.GetSessionAccessTokenByIDAndAliasParams(arg))
}

func (a *Adapter) GetTotpEnrollmentByID(ctx context.Context, arg gen.GetTotpEnrollmentByIDParams) (gen.TotpEnrollment, error) {
	r, err := a.q.GetTotpEnrollmentByID(ctx, sq.GetTotpEnrollmentByIDParams{ID: arg.ID, Alias: arg.Alias, ExpiresAt: arg.Now})
	return gen.TotpEnrollment(r), err
}

func (a *Adapter) ListProfileEngagements(ctx context.Context, alias string) ([]gen.ListProfileEngagementsRow, error) {
	rows, err := a.q.ListProfileEngagements(ctx, alias)
	return convertSlice(rows, func(r sq.ListProfileEngagementsRow) gen.ListProfileEngagementsRow {
		return gen.ListProfileEngagementsRow(r)
	}), err
}

func (a *Adapter) ListProfileTwoFactorDevices(ctx context.Context, alias string) ([]gen.ListProfileTwoFactorDevicesRow, error) {
	rows, err := a.q.ListProfileTwoFactorDevices(ctx, alias)
	return convertSlice(rows, func(r sq.ListProfileTwoFactorDevicesRow) gen.ListProfileTwoFactorDevicesRow {
		return gen.ListProfileTwoFactorDevicesRow(r)
	}), err
}

func (a *Adapter) ListSessionAccessTokensByAlias(ctx context.Context, alias string) ([]string, error) {
	return a.q.ListSessionAccessTokensByAlias(ctx, alias)
}

func (a *Adapter) ListSessionAccessTokensExcept(ctx context.Context, arg gen.ListSessionAccessTokensExceptParams) ([]string, error) {
	return a.q.ListSessionAccessTokensExcept(ctx, sq.ListSessionAccessTokensExceptParams(arg))
}

func (a *Adapter) ListSessionsByAlias(ctx context.Context, alias string) ([]gen.ListSessionsByAliasRow, error) {
	rows, err := a.q.ListSessionsByAlias(ctx, alias)
	return convertSlice(rows, func(r sq.ListSessionsByAliasRow) gen.ListSessionsByAliasRow {
		return gen.ListSessionsByAliasRow(r)
	}), err
}

func (a *Adapter) ListTotpDeviceSecretsByUserID(ctx context.Context, userID uuid.UUID) ([]gen.ListTotpDeviceSecretsByUserIDRow, error) {
	rows, err := a.q.ListTotpDeviceSecretsByUserID(ctx, userID)
	return convertSlice(rows, func(r sq.ListTotpDeviceSecretsByUserIDRow) gen.ListTotpDeviceSecretsByUserIDRow {
		return gen.ListTotpDeviceSecretsByUserIDRow(r)
	}), err
}

func (a *Adapter) UpdatePasswordHashByAlias(ctx context.Context, arg gen.UpdatePasswordHashByAliasParams) error {
	return a.q.UpdatePasswordHashByAlias(ctx, sq.UpdatePasswordHashByAliasParams{
		Alias:        arg.Alias,
		PasswordHash: arg.PasswordHash,
		UpdatedAt:    arg.UpdatedAt,
	})
}

func (a *Adapter) UpdateProfileFields(ctx context.Context, arg gen.UpdateProfileFieldsParams) (gen.UpdateProfileFieldsRow, error) {
	r, err := a.q.UpdateProfileFields(ctx, sq.UpdateProfileFieldsParams{
		Alias:     arg.Alias,
		FirstName: arg.FirstName,
		LastName:  arg.LastName,
		Email:     arg.Email,
		PhotoUrl:  arg.PhotoUrl,
		UpdatedAt: arg.UpdatedAt,
		Alias_2:   arg.Alias_2,
	})
	return gen.UpdateProfileFieldsRow(r), err
}

// ── settings ──────────────────────────────────────────────────────────────────

func (a *Adapter) ClearSettingsConfigPendingReload(ctx context.Context) error {
	return a.q.ClearSettingsConfigPendingReload(ctx)
}

func (a *Adapter) GetSecret(ctx context.Context, key string) (gen.SettingsSecret, error) {
	r, err := a.q.GetSecret(ctx, key)
	return gen.SettingsSecret(r), err
}

func (a *Adapter) GetSecretValue(ctx context.Context, key string) (gen.GetSecretValueRow, error) {
	r, err := a.q.GetSecretValue(ctx, key)
	return gen.GetSecretValueRow(r), err
}

func (a *Adapter) GetSecurityPolicy(ctx context.Context) (gen.SettingsSecurity, error) {
	r, err := a.q.GetSecurityPolicy(ctx)
	return sqSecurityToGen(r), err
}

func (a *Adapter) GetServerSettings(ctx context.Context) (gen.SettingsServer, error) {
	r, err := a.q.GetServerSettings(ctx)
	return sqServerToGen(r), err
}

func (a *Adapter) GetSettingsConfig(ctx context.Context) (gen.GetSettingsConfigRow, error) {
	r, err := a.q.GetSettingsConfig(ctx)
	return gen.GetSettingsConfigRow(r), err
}

func (a *Adapter) ListSecrets(ctx context.Context) ([]gen.SettingsSecret, error) {
	rows, err := a.q.ListSecrets(ctx)
	return convertSlice(rows, func(r sq.SettingsSecret) gen.SettingsSecret { return gen.SettingsSecret(r) }), err
}

func (a *Adapter) UpdateSecurityPolicy(ctx context.Context, arg gen.UpdateSecurityPolicyParams) (gen.SettingsSecurity, error) {
	r, err := a.q.UpdateSecurityPolicy(ctx, sq.UpdateSecurityPolicyParams{
		LockoutThreshold: int64(arg.LockoutThreshold),
		RateLimitRps:     int64(arg.RateLimitRps),
		PasswordPolicy:   arg.PasswordPolicy,
		UpdatedAt:        arg.UpdatedAt,
	})
	return sqSecurityToGen(r), err
}

func (a *Adapter) UpdateServerSettings(ctx context.Context, arg gen.UpdateServerSettingsParams) (gen.SettingsServer, error) {
	r, err := a.q.UpdateServerSettings(ctx, sq.UpdateServerSettingsParams{
		HttpPort:    int64(arg.HttpPort),
		Transport:   arg.Transport,
		SslMode:     arg.SslMode,
		RateLimit:   arg.RateLimit,
		Certificate: arg.Certificate,
		UpdatedAt:   arg.UpdatedAt,
	})
	return sqServerToGen(r), err
}

func (a *Adapter) UpdateSettingsConfig(ctx context.Context, arg gen.UpdateSettingsConfigParams) (gen.UpdateSettingsConfigRow, error) {
	r, err := a.q.UpdateSettingsConfig(ctx, sq.UpdateSettingsConfigParams(arg))
	return gen.UpdateSettingsConfigRow(r), err
}

func (a *Adapter) UpsertSecret(ctx context.Context, arg gen.UpsertSecretParams) (gen.SettingsSecret, error) {
	r, err := a.q.UpsertSecret(ctx, sq.UpsertSecretParams(arg))
	return gen.SettingsSecret(r), err
}

func (a *Adapter) UpsertSecretValue(ctx context.Context, arg gen.UpsertSecretValueParams) error {
	return a.q.UpsertSecretValue(ctx, sq.UpsertSecretValueParams(arg))
}

func (a *Adapter) UpsertSettingsConfig(ctx context.Context, arg gen.UpsertSettingsConfigParams) (gen.UpsertSettingsConfigRow, error) {
	r, err := a.q.UpsertSettingsConfig(ctx, sq.UpsertSettingsConfigParams(arg))
	return gen.UpsertSettingsConfigRow(r), err
}

// ── users (admin + session + 2FA) ─────────────────────────────────────────────

func (a *Adapter) CountUserDevices(ctx context.Context, userID uuid.UUID) (int64, error) {
	return a.q.CountUserDevices(ctx, userID)
}

func (a *Adapter) DeleteUserRole(ctx context.Context, userID uuid.UUID) error {
	return a.q.DeleteUserRole(ctx, userID)
}

func (a *Adapter) DeleteUserSession(ctx context.Context, arg gen.DeleteUserSessionParams) error {
	return a.q.DeleteUserSession(ctx, sq.DeleteUserSessionParams(arg))
}

func (a *Adapter) GetUserSessionAccessTokenByID(ctx context.Context, arg gen.GetUserSessionAccessTokenByIDParams) (string, error) {
	return a.q.GetUserSessionAccessTokenByID(ctx, sq.GetUserSessionAccessTokenByIDParams(arg))
}

func (a *Adapter) ListRoles(ctx context.Context) ([]gen.Role, error) {
	rows, err := a.q.ListRoles(ctx)
	return convertSlice(rows, func(r sq.Role) gen.Role { return gen.Role(r) }), err
}

func (a *Adapter) ListUserSessionAccessTokens(ctx context.Context, userID uuid.UUID) ([]string, error) {
	return a.q.ListUserSessionAccessTokens(ctx, userID)
}

func (a *Adapter) ListUserSessions(ctx context.Context, userID uuid.UUID) ([]gen.Session, error) {
	rows, err := a.q.ListUserSessions(ctx, userID)
	return convertSlice(rows, func(r sq.Session) gen.Session { return gen.Session(r) }), err
}

func (a *Adapter) ListUserTwoFactorDevices(ctx context.Context, userID uuid.UUID) ([]gen.ListUserTwoFactorDevicesRow, error) {
	rows, err := a.q.ListUserTwoFactorDevices(ctx, userID)
	return convertSlice(rows, func(r sq.ListUserTwoFactorDevicesRow) gen.ListUserTwoFactorDevicesRow {
		return gen.ListUserTwoFactorDevicesRow(r)
	}), err
}

func (a *Adapter) ListUsers(ctx context.Context) ([]gen.ListUsersRow, error) {
	rows, err := a.q.ListUsers(ctx)
	return convertSlice(rows, func(r sq.ListUsersRow) gen.ListUsersRow { return gen.ListUsersRow(r) }), err
}

func (a *Adapter) ListUsersByRole(ctx context.Context, roleID string) ([]gen.ListUsersByRoleRow, error) {
	rows, err := a.q.ListUsersByRole(ctx, roleID)
	return convertSlice(rows, func(r sq.ListUsersByRoleRow) gen.ListUsersByRoleRow { return gen.ListUsersByRoleRow(r) }), err
}

func (a *Adapter) ListUsersForBackup(ctx context.Context) ([]gen.ListUsersForBackupRow, error) {
	rows, err := a.q.ListUsersForBackup(ctx)
	return convertSlice(rows, func(r sq.ListUsersForBackupRow) gen.ListUsersForBackupRow {
		return gen.ListUsersForBackupRow(r)
	}), err
}

func (a *Adapter) RevokeAllUserSessions(ctx context.Context, userID uuid.UUID) error {
	return a.q.RevokeAllUserSessions(ctx, userID)
}

func (a *Adapter) SoftDeleteAllUserDevices(ctx context.Context, arg gen.SoftDeleteAllUserDevicesParams) error {
	return a.q.SoftDeleteAllUserDevices(ctx, sq.SoftDeleteAllUserDevicesParams{
		UserID:    arg.UserID,
		DeletedAt: arg.DeletedAt,
	})
}

func (a *Adapter) SoftDeleteUserDevice(ctx context.Context, arg gen.SoftDeleteUserDeviceParams) error {
	return a.q.SoftDeleteUserDevice(ctx, sq.SoftDeleteUserDeviceParams{
		ID:        arg.ID,
		UserID:    arg.UserID,
		DeletedAt: arg.DeletedAt,
	})
}

func (a *Adapter) UpsertBackupUser(ctx context.Context, arg gen.UpsertBackupUserParams) error {
	return a.q.UpsertBackupUser(ctx, sq.UpsertBackupUserParams(arg))
}

// ── sending profiles ──────────────────────────────────────────────────────────

func (a *Adapter) CreateSendingProfile(ctx context.Context, arg gen.CreateSendingProfileParams) (gen.CreateSendingProfileRow, error) {
	r, err := a.q.CreateSendingProfile(ctx, sq.CreateSendingProfileParams(arg))
	return gen.CreateSendingProfileRow(r), err
}

func (a *Adapter) GetSendingProfile(ctx context.Context, id uuid.UUID) (gen.GetSendingProfileRow, error) {
	r, err := a.q.GetSendingProfile(ctx, id)
	return gen.GetSendingProfileRow(r), err
}

func (a *Adapter) ListSendingProfiles(ctx context.Context) ([]gen.ListSendingProfilesRow, error) {
	rows, err := a.q.ListSendingProfiles(ctx)
	return convertSlice(rows, func(r sq.ListSendingProfilesRow) gen.ListSendingProfilesRow {
		return gen.ListSendingProfilesRow(r)
	}), err
}

func (a *Adapter) SoftDeleteSendingProfile(ctx context.Context, arg gen.SoftDeleteSendingProfileParams) error {
	return a.q.SoftDeleteSendingProfile(ctx, sq.SoftDeleteSendingProfileParams{
		ID:        arg.ID,
		DeletedAt: arg.DeletedAt,
	})
}

func (a *Adapter) UpdateSendingProfile(ctx context.Context, arg gen.UpdateSendingProfileParams) (gen.UpdateSendingProfileRow, error) {
	r, err := a.q.UpdateSendingProfile(ctx, sq.UpdateSendingProfileParams{
		ID:                  arg.ID,
		Name:                arg.Name,
		FromAddress:         arg.FromAddress,
		AuthEnabled:         arg.AuthEnabled,
		CredentialSecretKey: arg.CredentialSecretKey,
		DkimSelector:        arg.DkimSelector,
		DkimSigning:         arg.DkimSigning,
		Domain:              arg.Domain,
		EhloHostname:        arg.EhloHostname,
		EnvelopeFrom:        arg.EnvelopeFrom,
		TransportSecurity:   arg.TransportSecurity,
		UpdatedAt:           arg.UpdatedAt,
	})
	return gen.UpdateSendingProfileRow(r), err
}

// ── webauthn ──────────────────────────────────────────────────────────────────

func (a *Adapter) DeleteWebAuthnSession(ctx context.Context, id uuid.UUID) error {
	return a.q.DeleteWebAuthnSession(ctx, id)
}

func (a *Adapter) GetWebAuthnSession(ctx context.Context, arg gen.GetWebAuthnSessionParams) (gen.WebauthnSession, error) {
	r, err := a.q.GetWebAuthnSession(ctx, sq.GetWebAuthnSessionParams{ID: arg.ID, UserID: arg.UserID, ExpiresAt: arg.Now})
	return gen.WebauthnSession(r), err
}

func (a *Adapter) InsertWebAuthnCredential(ctx context.Context, arg gen.InsertWebAuthnCredentialParams) (gen.InsertWebAuthnCredentialRow, error) {
	r, err := a.q.InsertWebAuthnCredential(ctx, sq.InsertWebAuthnCredentialParams(arg))
	return gen.InsertWebAuthnCredentialRow(r), err
}

func (a *Adapter) ListWebAuthnCredentialsByUserID(ctx context.Context, userID uuid.UUID) ([]gen.ListWebAuthnCredentialsByUserIDRow, error) {
	rows, err := a.q.ListWebAuthnCredentialsByUserID(ctx, userID)
	return convertSlice(rows, func(r sq.ListWebAuthnCredentialsByUserIDRow) gen.ListWebAuthnCredentialsByUserIDRow {
		return gen.ListWebAuthnCredentialsByUserIDRow(r)
	}), err
}

func (a *Adapter) UpdateWebAuthnCredentialSignCount(ctx context.Context, arg gen.UpdateWebAuthnCredentialSignCountParams) error {
	return a.q.UpdateWebAuthnCredentialSignCount(ctx, sq.UpdateWebAuthnCredentialSignCountParams{
		UserID:       arg.UserID,
		CredentialID: arg.CredentialID,
		SignCount:    arg.SignCount,
		UpdatedAt:    arg.UpdatedAt,
	})
}

func (a *Adapter) UpsertWebAuthnSession(ctx context.Context, arg gen.UpsertWebAuthnSessionParams) error {
	return a.q.UpsertWebAuthnSession(ctx, sq.UpsertWebAuthnSessionParams(arg))
}

// Mgmt logs are Postgres/mgt-only. SQLite adapter stubs satisfy gen.Querier.
func (a *Adapter) GetMgmtLog(ctx context.Context, id uuid.UUID) (gen.MgmtLog, error) {
	return gen.MgmtLog{}, sql.ErrNoRows
}

func (a *Adapter) ListMgmtLogs(ctx context.Context, limit int32) ([]gen.MgmtLog, error) {
	return []gen.MgmtLog{}, nil
}

func (a *Adapter) InsertMgmtLog(ctx context.Context, arg gen.InsertMgmtLogParams) (gen.MgmtLog, error) {
	return gen.MgmtLog{}, sql.ErrNoRows
}

// Signatures catalog is Postgres/mgt-only. SQLite adapter stubs satisfy gen.Querier.

func (a *Adapter) DeleteSignatureMembership(ctx context.Context, arg gen.DeleteSignatureMembershipParams) error {
	return nil
}

func (a *Adapter) GetLiveSignature(ctx context.Context, id uuid.UUID) (gen.GetLiveSignatureRow, error) {
	return gen.GetLiveSignatureRow{}, sql.ErrNoRows
}

func (a *Adapter) GetSignatureByID(ctx context.Context, id uuid.UUID) (gen.Signature, error) {
	return gen.Signature{}, sql.ErrNoRows
}

func (a *Adapter) GetSignatureByKindValue(ctx context.Context, arg gen.GetSignatureByKindValueParams) (gen.Signature, error) {
	return gen.Signature{}, sql.ErrNoRows
}

func (a *Adapter) GetSignatureListSource(ctx context.Context, id uuid.UUID) (gen.SignatureListSource, error) {
	return gen.SignatureListSource{}, sql.ErrNoRows
}

func (a *Adapter) GetSignatureListSourceByModuleID(ctx context.Context, moduleID string) (gen.SignatureListSource, error) {
	return gen.SignatureListSource{}, sql.ErrNoRows
}

func (a *Adapter) InsertSignature(ctx context.Context, arg gen.InsertSignatureParams) (gen.Signature, error) {
	return gen.Signature{}, sql.ErrNoRows
}

func (a *Adapter) InsertSignatureEvent(ctx context.Context, arg gen.InsertSignatureEventParams) (gen.SignatureEvent, error) {
	return gen.SignatureEvent{}, sql.ErrNoRows
}

func (a *Adapter) InsertSignatureListSource(ctx context.Context, arg gen.InsertSignatureListSourceParams) (gen.SignatureListSource, error) {
	return gen.SignatureListSource{}, sql.ErrNoRows
}

func (a *Adapter) ListLiveSignatures(ctx context.Context, arg gen.ListLiveSignaturesParams) ([]gen.ListLiveSignaturesRow, error) {
	return []gen.ListLiveSignaturesRow{}, nil
}

func (a *Adapter) ListBlockSetCandidates(ctx context.Context) ([]gen.ListBlockSetCandidatesRow, error) {
	return []gen.ListBlockSetCandidatesRow{}, nil
}

func (a *Adapter) ListSignatureEvents(ctx context.Context, arg gen.ListSignatureEventsParams) ([]gen.SignatureEvent, error) {
	return []gen.SignatureEvent{}, nil
}

func (a *Adapter) ListSignatureListSources(ctx context.Context) ([]gen.SignatureListSource, error) {
	return []gen.SignatureListSource{}, nil
}

func (a *Adapter) ListSignatureMemberships(ctx context.Context, signatureID uuid.UUID) ([]gen.SignatureListMembership, error) {
	return []gen.SignatureListMembership{}, nil
}

func (a *Adapter) ListSignatureMembershipsBySource(ctx context.Context, sourceID uuid.UUID) ([]gen.SignatureListMembership, error) {
	return []gen.SignatureListMembership{}, nil
}

func (a *Adapter) PatchSignatureLabels(ctx context.Context, arg gen.PatchSignatureLabelsParams) (gen.Signature, error) {
	return gen.Signature{}, sql.ErrNoRows
}

func (a *Adapter) RestoreSignature(ctx context.Context, arg gen.RestoreSignatureParams) (gen.Signature, error) {
	return gen.Signature{}, sql.ErrNoRows
}

func (a *Adapter) SoftDeleteSignature(ctx context.Context, arg gen.SoftDeleteSignatureParams) error {
	return nil
}

func (a *Adapter) SoftDeleteSignatureListSource(ctx context.Context, arg gen.SoftDeleteSignatureListSourceParams) error {
	return nil
}

func (a *Adapter) StampSignatureOrigin(ctx context.Context, arg gen.StampSignatureOriginParams) error {
	return nil
}

func (a *Adapter) SetSignatureVerdictBad(ctx context.Context, arg gen.SetSignatureVerdictBadParams) (gen.Signature, error) {
	return gen.Signature{}, sql.ErrNoRows
}

func (a *Adapter) GetSignatureTailCursor(ctx context.Context, site string) (gen.SignatureTailCursor, error) {
	return gen.SignatureTailCursor{}, sql.ErrNoRows
}

func (a *Adapter) ListSignatureTailCursors(ctx context.Context) ([]gen.SignatureTailCursor, error) {
	return []gen.SignatureTailCursor{}, nil
}

func (a *Adapter) UpsertSignatureTailCursor(ctx context.Context, arg gen.UpsertSignatureTailCursorParams) (gen.SignatureTailCursor, error) {
	return gen.SignatureTailCursor{}, sql.ErrNoRows
}

func (a *Adapter) SoftDeleteAgedGoodSignatures(ctx context.Context, arg gen.SoftDeleteAgedGoodSignaturesParams) (int64, error) {
	return 0, nil
}

func (a *Adapter) SoftDeleteAgedHoneypotOverflow(ctx context.Context, arg gen.SoftDeleteAgedHoneypotOverflowParams) (int64, error) {
	return 0, nil
}

func (a *Adapter) SoftDeleteAgedSignatureEvents(ctx context.Context, arg gen.SoftDeleteAgedSignatureEventsParams) (int64, error) {
	return 0, nil
}

func (a *Adapter) TouchSignatureListSourceRefresh(ctx context.Context, arg gen.TouchSignatureListSourceRefreshParams) (gen.SignatureListSource, error) {
	return gen.SignatureListSource{}, sql.ErrNoRows
}

func (a *Adapter) TouchSignatureSeen(ctx context.Context, arg gen.TouchSignatureSeenParams) (gen.Signature, error) {
	return gen.Signature{}, sql.ErrNoRows
}

func (a *Adapter) UpdateSignatureListSource(ctx context.Context, arg gen.UpdateSignatureListSourceParams) (gen.SignatureListSource, error) {
	return gen.SignatureListSource{}, sql.ErrNoRows
}

func (a *Adapter) UpsertSignatureMembership(ctx context.Context, arg gen.UpsertSignatureMembershipParams) error {
	return nil
}

var _ gen.Querier = (*Adapter)(nil)
