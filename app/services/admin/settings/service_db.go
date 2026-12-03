package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/3a9f6a8896/kcaddy2/app/workers"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// NewDBService returns an admin settings Service backed by PostgreSQL.
// result carries the resolved config path and content used for the startup upsert.
// n may be nil — WS broadcasts are skipped if no notifier is provided.
func NewDBService(db *store.DB, result *config.LoadResult, n port.Notifier) *Service {
	svc := &Service{db: db, notifier: n}
	if result != nil {
		svc.configPath = result.Path
		_ = svc.startupUpsert(context.Background(), result)
	}
	return svc
}

// startupUpsert pushes disk config → DB (settings_config + settings_server + settings_security).
// Does not set pending_reload; this is idempotent on every process start.
func (s *Service) startupUpsert(ctx context.Context, result *config.LoadResult) error {
	content := string(config.DefaultYAML())
	if data, err := os.ReadFile(result.Path); err == nil {
		content = string(data)
	}
	if _, err := s.db.Q().UpsertSettingsConfig(ctx, gen.UpsertSettingsConfigParams{
		Content: content,
		Version: randomID("cfg"),
		Path:    result.Path,
	}); err != nil {
		return err
	}

	// Sync settings_server and settings_security from the parsed config so form-based
	// tabs always reflect what's on disk, not stale DB rows from a previous run.
	cfg := result.Config
	ppJSON, err := json.Marshal(map[string]int32{
		"min_length":            cfg.Security.PasswordPolicy.MinLength,
		"min_character_classes": cfg.Security.PasswordPolicy.MinCharacterClasses,
		"min_strength_score":    cfg.Security.PasswordPolicy.MinStrengthScore,
	})
	if err != nil {
		ppJSON = []byte(`{"min_length":12,"min_character_classes":3,"min_strength_score":3}`)
	}

	syncNow := time.Now().UTC()
	_, _ = s.db.Q().UpdateServerSettings(ctx, gen.UpdateServerSettingsParams{
		HttpPort:  int32(cfg.Server.Port),
		Transport: cfg.Server.Transport,
		SslMode:   sql.NullString{String: cfg.Server.SSLMode, Valid: cfg.Server.SSLMode != ""},
		UpdatedAt: syncNow,
	})

	_, _ = s.db.Q().UpdateSecurityPolicy(ctx, gen.UpdateSecurityPolicyParams{
		LockoutThreshold: cfg.Security.LockoutThreshold,
		RateLimitRps:     cfg.Security.RateLimitRPS,
		PasswordPolicy:   ppJSON,
		UpdatedAt:        syncNow,
	})

	return nil
}

func (s *Service) dbGetConfig(ctx context.Context) api.ConfigDocument {
	row, err := s.db.Q().GetSettingsConfig(ctx)
	if err != nil {
		now := time.Now().UTC()
		v := "cfg-v1"
		pending := false
		return api.ConfigDocument{Content: "# config\n", UpdatedAt: &now, Version: &v, PendingReload: &pending}
	}
	doc := api.ConfigDocument{
		Content:       row.Content,
		UpdatedAt:     &row.UpdatedAt,
		Version:       &row.Version,
		PendingReload: boolPtr(bool(row.PendingReload)),
	}
	if row.Path != "" {
		doc.Path = &row.Path
	}
	return doc
}

func (s *Service) dbUpdateConfig(ctx context.Context, update api.ConfigUpdate) api.ConfigDocument {
	version := randomID("cfg")
	row, err := s.db.Q().UpdateSettingsConfig(ctx, gen.UpdateSettingsConfigParams{
		Content:   update.Content,
		Version:   version,
		Path:      s.configPath,
		UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		return s.dbGetConfig(ctx)
	}
	_ = s.writeDiskFromContent(update.Content)
	audit.AdminConfigSave(ctx, s.configPath)
	doc := api.ConfigDocument{
		Content:       row.Content,
		UpdatedAt:     &row.UpdatedAt,
		Version:       &row.Version,
		PendingReload: boolPtr(bool(row.PendingReload)),
	}
	if row.Path != "" {
		doc.Path = &row.Path
	}
	return doc
}

func (s *Service) dbListSecrets(ctx context.Context) api.SecretStatusList {
	rows, err := s.db.Q().ListSecrets(ctx)
	if err != nil {
		return api.SecretStatusList{Data: []api.SecretStatus{}, NextCursor: nil}
	}
	items := make([]api.SecretStatus, 0, len(rows))
	for _, r := range rows {
		ss := api.SecretStatus{Key: r.Key, IsSet: bool(r.IsSet)}
		if r.LastSetAt.Valid {
			ss.LastSetAt = &r.LastSetAt.Time
		}
		items = append(items, ss)
	}
	return api.SecretStatusList{Data: items, NextCursor: nil}
}

func (s *Service) dbGetSecretStatus(ctx context.Context, secretKey string) (api.SecretStatus, error) {
	r, err := s.db.Q().GetSecret(ctx, secretKey)
	if err != nil {
		return api.SecretStatus{}, ErrSecretNotFound
	}
	ss := api.SecretStatus{Key: r.Key, IsSet: bool(r.IsSet)}
	if r.LastSetAt.Valid {
		ss.LastSetAt = &r.LastSetAt.Time
	}
	return ss, nil
}

func (s *Service) dbSetSecret(ctx context.Context, secretKey string, req api.SecretSetRequest) api.SecretStatus {
	now := time.Now().UTC()
	if strings.TrimSpace(req.Value) != "" {
		enc, err := auth.EncryptSecret(req.Value)
		if err == nil {
			_ = s.db.Q().UpsertSecretValue(ctx, gen.UpsertSecretValueParams{
				Key:            secretKey,
				ValueEncrypted: enc,
				UpdatedAt:      now,
			})
		}
	}
	row, err := s.db.Q().UpsertSecret(ctx, gen.UpsertSecretParams{
		Key:       secretKey,
		IsSet:     true,
		LastSetAt: sql.NullTime{Time: now, Valid: true},
	})
	if err != nil {
		return api.SecretStatus{Key: secretKey, IsSet: true, LastSetAt: &now}
	}
	audit.AdminSecretSet(ctx, secretKey)
	ss := api.SecretStatus{Key: row.Key, IsSet: bool(row.IsSet)}
	if row.LastSetAt.Valid {
		ss.LastSetAt = &row.LastSetAt.Time
	}
	return ss
}

func (s *Service) dbRotateSecret(ctx context.Context, secretKey string) (api.OperationAccepted, error) {
	if _, err := s.dbGetSecretStatus(ctx, secretKey); err != nil {
		return api.OperationAccepted{}, ErrSecretNotFound
	}
	opID := newUUID()
	if err := workers.EnqueueSecretRotate(ctx, opID.String(), secretKey); err != nil {
		return api.OperationAccepted{}, err
	}
	return api.OperationAccepted{
		OperationId: opID,
		Status:      api.OperationAcceptedStatusAccepted,
	}, nil
}

func (s *Service) dbGetServerSettings(ctx context.Context) api.ServerSettings {
	row, err := s.db.Q().GetServerSettings(ctx)
	if err != nil {
		sslMode := api.ServerSettingsSslModeSelfSigned
		transport := api.ServerSettingsTransportHttp
		return api.ServerSettings{HttpPort: 8080, Transport: transport, SslMode: &sslMode}
	}
	transport := api.ServerSettingsTransport(row.Transport)
	srv := api.ServerSettings{
		HttpPort:  row.HttpPort,
		Transport: transport,
	}
	if row.SslMode.Valid {
		mode := api.ServerSettingsSslMode(row.SslMode.String)
		srv.SslMode = &mode
	}
	if row.RateLimit.Valid {
		var rl api.RateLimitSettings
		if err := json.Unmarshal(row.RateLimit.RawMessage, &rl); err == nil {
			srv.RateLimit = &rl
		}
	}
	if row.Certificate.Valid {
		var cert api.CertificateInfo
		if err := json.Unmarshal(row.Certificate.RawMessage, &cert); err == nil {
			srv.Certificate = &cert
		}
	}
	return srv
}

func (s *Service) dbUpdateServerSettings(ctx context.Context, update api.ServerSettingsUpdate) api.ServerSettings {
	q := s.db.Q()

	current := s.dbGetServerSettings(ctx)

	newPort := current.HttpPort
	if update.HttpPort != nil {
		newPort = *update.HttpPort
		current.HttpPort = newPort
	}
	newTransport := string(current.Transport)
	if update.Transport != nil {
		newTransport = string(*update.Transport)
		current.Transport = api.ServerSettingsTransport(*update.Transport)
	}
	var sslMode sql.NullString
	if update.SslMode != nil {
		sslMode = sql.NullString{String: string(*update.SslMode), Valid: true}
		mode := api.ServerSettingsSslMode(*update.SslMode)
		current.SslMode = &mode
	}

	_, _ = q.UpdateServerSettings(ctx, gen.UpdateServerSettingsParams{
		HttpPort:  newPort,
		Transport: newTransport,
		SslMode:   sslMode,
		UpdatedAt: time.Now().UTC(),
	})

	_ = s.generateAndPersist(ctx)
	return current
}

func (s *Service) dbGetSecurityPolicy(ctx context.Context) api.SecurityPolicy {
	row, err := s.db.Q().GetSecurityPolicy(ctx)
	if err != nil {
		return api.SecurityPolicy{
			LockoutThreshold: 5,
			RateLimitRps:     100,
			PasswordPolicy: api.PasswordPolicy{
				MinLength:           12,
				MinCharacterClasses: 3,
				MinStrengthScore:    3,
			},
		}
	}
	sp := api.SecurityPolicy{
		LockoutThreshold: row.LockoutThreshold,
		RateLimitRps:     row.RateLimitRps,
	}
	if err := json.Unmarshal(row.PasswordPolicy, &sp.PasswordPolicy); err != nil {
		sp.PasswordPolicy = api.PasswordPolicy{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3}
	}
	return sp
}

func (s *Service) dbUpdateSecurityPolicy(ctx context.Context, update api.SecurityPolicyUpdate) api.SecurityPolicy {
	q := s.db.Q()

	current := s.dbGetSecurityPolicy(ctx)
	if update.LockoutThreshold != nil {
		current.LockoutThreshold = *update.LockoutThreshold
	}
	if update.RateLimitRps != nil {
		current.RateLimitRps = *update.RateLimitRps
	}
	if update.PasswordPolicy != nil {
		current.PasswordPolicy = *update.PasswordPolicy
	}

	ppJSON, _ := json.Marshal(current.PasswordPolicy)

	_, _ = q.UpdateSecurityPolicy(ctx, gen.UpdateSecurityPolicyParams{
		LockoutThreshold: current.LockoutThreshold,
		RateLimitRps:     current.RateLimitRps,
		PasswordPolicy:   ppJSON,
		UpdatedAt:        time.Now().UTC(),
	})

	_ = s.generateAndPersist(ctx)
	return current
}

func (s *Service) dbListSendingProfiles(ctx context.Context) api.SendingProfileList {
	rows, _ := s.db.Q().ListSendingProfiles(ctx)
	items := make([]api.SendingProfile, 0, len(rows))
	for _, r := range rows {
		items = append(items, sendingProfileRowToAPI(r))
	}
	return api.SendingProfileList{Data: items, NextCursor: nil}
}

func (s *Service) dbCreateSendingProfile(ctx context.Context, req api.SendingProfileCreate) api.SendingProfile {
	var ts sql.NullString
	if req.TransportSecurity != nil {
		ts = sql.NullString{String: string(*req.TransportSecurity), Valid: true}
	}
	var credKey, dkimSel, domain, ehlo, envFrom sql.NullString
	var authEnabled, dkimSigning stypes.NullBoolInt
	if req.CredentialSecretKey != nil {
		credKey = sql.NullString{String: *req.CredentialSecretKey, Valid: true}
	}
	if req.DkimSelector != nil {
		dkimSel = sql.NullString{String: *req.DkimSelector, Valid: true}
	}
	if req.Domain != nil {
		domain = sql.NullString{String: *req.Domain, Valid: true}
	}
	if req.EhloHostname != nil {
		ehlo = sql.NullString{String: *req.EhloHostname, Valid: true}
	}
	if req.EnvelopeFrom != nil {
		envFrom = sql.NullString{String: *req.EnvelopeFrom, Valid: true}
	}
	if req.AuthEnabled != nil {
		authEnabled = stypes.NullBoolInt{Bool: *req.AuthEnabled, Valid: true}
	}
	if req.DkimSigning != nil {
		dkimSigning = stypes.NullBoolInt{Bool: *req.DkimSigning, Valid: true}
	}

	spID, _ := uuid.NewV7()
	spNow := time.Now().UTC()
	row, err := s.db.Q().CreateSendingProfile(ctx, gen.CreateSendingProfileParams{
		ID:                  spID,
		Name:                req.Name,
		FromAddress:         string(req.FromAddress),
		AuthEnabled:         authEnabled,
		CredentialSecretKey: credKey,
		DkimSelector:        dkimSel,
		DkimSigning:         dkimSigning,
		Domain:              domain,
		EhloHostname:        ehlo,
		EnvelopeFrom:        envFrom,
		TransportSecurity:   ts,
		CreatedAt:           spNow,
		UpdatedAt:           spNow,
	})
	if err != nil {
		now := time.Now().UTC()
		return api.SendingProfile{
			Id:          newUUID(),
			Name:        req.Name,
			FromAddress: req.FromAddress,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
	}
	audit.AdminSendingProfileCreate(ctx, req.Name, string(req.FromAddress))
	return createSendingProfileRowToAPI(row)
}

func (s *Service) dbGetSendingProfile(ctx context.Context, profileID openapi_types.UUID) (api.SendingProfile, error) {
	row, err := s.db.Q().GetSendingProfile(ctx, uuid.UUID(profileID))
	if err != nil {
		return api.SendingProfile{}, ErrSendingProfileNotFound
	}
	return getSendingProfileRowToAPI(row), nil
}

func (s *Service) dbUpdateSendingProfile(ctx context.Context, profileID openapi_types.UUID, req api.SendingProfileUpdate) (api.SendingProfile, error) {
	id := uuid.UUID(profileID)

	// Fetch current to supply non-null COALESCE params.
	current, err := s.db.Q().GetSendingProfile(ctx, id)
	if err != nil {
		return api.SendingProfile{}, ErrSendingProfileNotFound
	}

	newName := current.Name
	if req.Name != nil {
		newName = *req.Name
	}
	newFromAddr := current.FromAddress
	if req.FromAddress != nil {
		newFromAddr = string(*req.FromAddress)
	}

	var credKey, dkimSel, domain, ehlo, envFrom, ts sql.NullString
	var authEnabled, dkimSigning stypes.NullBoolInt

	if req.CredentialSecretKey != nil {
		credKey = sql.NullString{String: *req.CredentialSecretKey, Valid: true}
	} else {
		credKey = current.CredentialSecretKey
	}
	if req.DkimSelector != nil {
		dkimSel = sql.NullString{String: *req.DkimSelector, Valid: true}
	} else {
		dkimSel = current.DkimSelector
	}
	if req.Domain != nil {
		domain = sql.NullString{String: *req.Domain, Valid: true}
	} else {
		domain = current.Domain
	}
	if req.EhloHostname != nil {
		ehlo = sql.NullString{String: *req.EhloHostname, Valid: true}
	} else {
		ehlo = current.EhloHostname
	}
	if req.EnvelopeFrom != nil {
		envFrom = sql.NullString{String: *req.EnvelopeFrom, Valid: true}
	} else {
		envFrom = current.EnvelopeFrom
	}
	if req.TransportSecurity != nil {
		ts = sql.NullString{String: string(*req.TransportSecurity), Valid: true}
	} else {
		ts = current.TransportSecurity
	}
	if req.AuthEnabled != nil {
		authEnabled = stypes.NullBoolInt{Bool: *req.AuthEnabled, Valid: true}
	} else {
		authEnabled = current.AuthEnabled
	}
	if req.DkimSigning != nil {
		dkimSigning = stypes.NullBoolInt{Bool: *req.DkimSigning, Valid: true}
	} else {
		dkimSigning = current.DkimSigning
	}

	row, err := s.db.Q().UpdateSendingProfile(ctx, gen.UpdateSendingProfileParams{
		ID:                  id,
		Name:                newName,
		FromAddress:         newFromAddr,
		AuthEnabled:         authEnabled,
		CredentialSecretKey: credKey,
		DkimSelector:        dkimSel,
		DkimSigning:         dkimSigning,
		Domain:              domain,
		EhloHostname:        ehlo,
		EnvelopeFrom:        envFrom,
		TransportSecurity:   ts,
		UpdatedAt:           time.Now().UTC(),
	})
	if err != nil {
		return api.SendingProfile{}, ErrSendingProfileNotFound
	}
	audit.AdminSendingProfileUpdate(ctx, profileID.String(), newName)
	return updateSendingProfileRowToAPI(row), nil
}

func (s *Service) dbDeleteSendingProfile(ctx context.Context, profileID openapi_types.UUID) error {
	audit.AdminSendingProfileDelete(ctx, profileID.String())
	return s.db.Q().SoftDeleteSendingProfile(ctx, gen.SoftDeleteSendingProfileParams{
		ID:        uuid.UUID(profileID),
		DeletedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true},
	})
}

// Row converters.

func sendingProfileRowToAPI(row gen.ListSendingProfilesRow) api.SendingProfile {
	p := api.SendingProfile{
		Id:          openapi_types.UUID(row.ID),
		Name:        row.Name,
		FromAddress: openapi_types.Email(row.FromAddress),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	if row.AuthEnabled.Valid {
		p.AuthEnabled = &row.AuthEnabled.Bool
	}
	if row.CredentialSecretKey.Valid {
		p.CredentialSecretKey = &row.CredentialSecretKey.String
	}
	if row.DkimSelector.Valid {
		p.DkimSelector = &row.DkimSelector.String
	}
	if row.DkimSigning.Valid {
		p.DkimSigning = &row.DkimSigning.Bool
	}
	if row.Domain.Valid {
		p.Domain = &row.Domain.String
	}
	if row.EhloHostname.Valid {
		p.EhloHostname = &row.EhloHostname.String
	}
	if row.EnvelopeFrom.Valid {
		p.EnvelopeFrom = &row.EnvelopeFrom.String
	}
	if row.TransportSecurity.Valid {
		ts := api.SendingProfileTransportSecurity(row.TransportSecurity.String)
		p.TransportSecurity = &ts
	}
	return p
}

func createSendingProfileRowToAPI(row gen.CreateSendingProfileRow) api.SendingProfile {
	p := api.SendingProfile{
		Id:          openapi_types.UUID(row.ID),
		Name:        row.Name,
		FromAddress: openapi_types.Email(row.FromAddress),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	if row.AuthEnabled.Valid {
		p.AuthEnabled = &row.AuthEnabled.Bool
	}
	if row.CredentialSecretKey.Valid {
		p.CredentialSecretKey = &row.CredentialSecretKey.String
	}
	if row.TransportSecurity.Valid {
		ts := api.SendingProfileTransportSecurity(row.TransportSecurity.String)
		p.TransportSecurity = &ts
	}
	return p
}

func getSendingProfileRowToAPI(row gen.GetSendingProfileRow) api.SendingProfile {
	p := api.SendingProfile{
		Id:          openapi_types.UUID(row.ID),
		Name:        row.Name,
		FromAddress: openapi_types.Email(row.FromAddress),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	if row.AuthEnabled.Valid {
		p.AuthEnabled = &row.AuthEnabled.Bool
	}
	if row.CredentialSecretKey.Valid {
		p.CredentialSecretKey = &row.CredentialSecretKey.String
	}
	if row.DkimSelector.Valid {
		p.DkimSelector = &row.DkimSelector.String
	}
	if row.DkimSigning.Valid {
		p.DkimSigning = &row.DkimSigning.Bool
	}
	if row.Domain.Valid {
		p.Domain = &row.Domain.String
	}
	if row.EhloHostname.Valid {
		p.EhloHostname = &row.EhloHostname.String
	}
	if row.EnvelopeFrom.Valid {
		p.EnvelopeFrom = &row.EnvelopeFrom.String
	}
	if row.TransportSecurity.Valid {
		ts := api.SendingProfileTransportSecurity(row.TransportSecurity.String)
		p.TransportSecurity = &ts
	}
	return p
}

func updateSendingProfileRowToAPI(row gen.UpdateSendingProfileRow) api.SendingProfile {
	p := api.SendingProfile{
		Id:          openapi_types.UUID(row.ID),
		Name:        row.Name,
		FromAddress: openapi_types.Email(row.FromAddress),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	if row.AuthEnabled.Valid {
		p.AuthEnabled = &row.AuthEnabled.Bool
	}
	if row.CredentialSecretKey.Valid {
		p.CredentialSecretKey = &row.CredentialSecretKey.String
	}
	if row.TransportSecurity.Valid {
		ts := api.SendingProfileTransportSecurity(row.TransportSecurity.String)
		p.TransportSecurity = &ts
	}
	return p
}

// Avoid unused import.
var _ = fmt.Sprintf
var _ uuid.UUID
