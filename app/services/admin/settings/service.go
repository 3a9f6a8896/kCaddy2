package settings

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/workers"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

var (
	ErrSendingProfileNotFound = errors.New("sending profile not found")
	ErrSecretNotFound         = errors.New("secret not found")
	ErrAsyncUnavailable       = errors.New("async jobs require database")
)

type Service struct {
	db         *store.DB     // nil = memory mode
	notifier   port.Notifier // nil = no WS broadcasts
	configPath string        // resolved path from LoadResult

	// memory-mode fields
	mu              sync.RWMutex
	config          api.ConfigDocument
	secrets         map[string]api.SecretStatus
	server          api.ServerSettings
	security        api.SecurityPolicy
	sendingProfiles map[openapi_types.UUID]api.SendingProfile
}

func NewService() *Service {
	now := time.Now().UTC()
	version := "cfg-v1"
	sslMode := api.ServerSettingsSslModeSelfSigned
	transport := api.ServerSettingsTransportHttp
	globalRPS := int32(500)
	rateLimit := api.RateLimitSettings{GlobalRps: &globalRPS}

	lockout := int32(5)
	rps := int32(100)
	minLength := int32(12)
	minClasses := int32(3)
	minStrength := int32(3)

	svc := &Service{
		config: api.ConfigDocument{
			Content:   "# mock config\napp:\n  name: kcaddy\n",
			UpdatedAt: &now,
			Version:   &version,
		},
		secrets: map[string]api.SecretStatus{
			"SMTP_PASSWORD": {Key: "SMTP_PASSWORD", IsSet: false},
			"JWT_SECRET":    {Key: "JWT_SECRET", IsSet: true, LastSetAt: &now},
			"DB_PASSWORD":   {Key: "DB_PASSWORD", IsSet: false},
		},
		server: api.ServerSettings{
			HttpPort:  8080,
			Transport: transport,
			SslMode:   &sslMode,
			RateLimit: &rateLimit,
			Certificate: &api.CertificateInfo{
				Subject:    strPtr("CN=localhost"),
				Issuer:     strPtr("CN=Mock CA"),
				NotBefore:  timePtr(now.Add(-24 * time.Hour)),
				NotAfter:   timePtr(now.Add(365 * 24 * time.Hour)),
				SelfSigned: boolPtr(true),
			},
		},
		security: api.SecurityPolicy{
			LockoutThreshold: lockout,
			RateLimitRps:     rps,
			PasswordPolicy: api.PasswordPolicy{
				MinLength:           minLength,
				MinCharacterClasses: minClasses,
				MinStrengthScore:    minStrength,
			},
		},
		sendingProfiles: map[openapi_types.UUID]api.SendingProfile{},
	}

	seedEmail := openapi_types.Email("noreply@example.com")
	seed := svc.CreateSendingProfile(context.Background(), api.SendingProfileCreate{
		Name:        "Default SMTP",
		FromAddress: seedEmail,
	})
	svc.sendingProfiles[seed.Id] = seed

	return svc
}

func (s *Service) GetConfig(ctx context.Context) api.ConfigDocument {
	if s.db != nil {
		return s.dbGetConfig(ctx)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}

func (s *Service) UpdateConfig(ctx context.Context, update api.ConfigUpdate) api.ConfigDocument {
	if s.db != nil {
		return s.dbUpdateConfig(ctx, update)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	version := randomID("cfg")
	s.config.Content = update.Content
	s.config.UpdatedAt = &now
	s.config.Version = &version
	return s.config
}

func (s *Service) ValidateConfig(update api.ConfigUpdate) api.ConfigValidationResult {
	cfg, err := config.Parse([]byte(update.Content))
	if err == nil {
		err = cfg.Validate()
	}
	if err != nil {
		msg := err.Error()
		return api.ConfigValidationResult{
			Valid: false,
			Errors: &[]struct {
				Line    *int32  `json:"line,omitempty"`
				Message string  `json:"message"`
				Path    *string `json:"path,omitempty"`
			}{{Message: msg}},
		}
	}
	return api.ConfigValidationResult{Valid: true}
}

func (s *Service) ReloadConfig() (api.OperationAccepted, error) {
	if s.db == nil {
		return api.OperationAccepted{}, ErrAsyncUnavailable
	}
	opID := newUUID()
	if err := workers.EnqueueConfigReload(context.Background(), opID.String()); err != nil {
		return api.OperationAccepted{}, err
	}
	return api.OperationAccepted{
		OperationId: opID,
		Status:      api.OperationAcceptedStatusAccepted,
	}, nil
}

func (s *Service) ListSecrets(ctx context.Context) api.SecretStatusList {
	if s.db != nil {
		return s.dbListSecrets(ctx)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]api.SecretStatus, 0, len(s.secrets))
	for _, secret := range s.secrets {
		items = append(items, secret)
	}
	return api.SecretStatusList{Data: items, NextCursor: nil}
}

func (s *Service) GetSecretStatus(ctx context.Context, secretKey string) (api.SecretStatus, error) {
	if s.db != nil {
		return s.dbGetSecretStatus(ctx, secretKey)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	status, ok := s.secrets[secretKey]
	if !ok {
		return api.SecretStatus{}, ErrSecretNotFound
	}
	return status, nil
}

func (s *Service) SetSecret(ctx context.Context, secretKey string, req api.SecretSetRequest) api.SecretStatus {
	if s.db != nil {
		return s.dbSetSecret(ctx, secretKey, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	status := api.SecretStatus{
		Key:       secretKey,
		IsSet:     true,
		LastSetAt: &now,
	}
	s.secrets[secretKey] = status
	return status
}

func (s *Service) RotateSecret(ctx context.Context, secretKey string) (api.OperationAccepted, error) {
	if s.db != nil {
		return s.dbRotateSecret(ctx, secretKey)
	}
	return api.OperationAccepted{}, ErrAsyncUnavailable
}

func (s *Service) GetServerSettings(ctx context.Context) api.ServerSettings {
	if s.db != nil {
		return s.dbGetServerSettings(ctx)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.server
}

func (s *Service) UpdateServerSettings(ctx context.Context, update api.ServerSettingsUpdate) api.ServerSettings {
	if s.db != nil {
		return s.dbUpdateServerSettings(ctx, update)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if update.HttpPort != nil {
		s.server.HttpPort = *update.HttpPort
	}
	if update.Transport != nil {
		s.server.Transport = api.ServerSettingsTransport(*update.Transport)
	}
	if update.SslMode != nil {
		mode := api.ServerSettingsSslMode(*update.SslMode)
		s.server.SslMode = &mode
	}
	if update.RateLimit != nil {
		s.server.RateLimit = update.RateLimit
	}
	return s.server
}

func (s *Service) UploadServerCertificate(req api.CertificateUploadRequest) api.CertificateInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	cert := api.CertificateInfo{
		Subject:    strPtr("CN=localhost"),
		Issuer:     strPtr("CN=Mock CA"),
		NotBefore:  timePtr(now.Add(-1 * time.Hour)),
		NotAfter:   timePtr(now.Add(365 * 24 * time.Hour)),
		SelfSigned: boolPtr(req.Mode == api.Generate || (req.SelfSigned != nil && *req.SelfSigned)),
	}
	s.server.Certificate = &cert
	return cert
}

func (s *Service) GetSecurityPolicy(ctx context.Context) api.SecurityPolicy {
	if s.db != nil {
		return s.dbGetSecurityPolicy(ctx)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.security
}

func (s *Service) UpdateSecurityPolicy(ctx context.Context, update api.SecurityPolicyUpdate) api.SecurityPolicy {
	if s.db != nil {
		return s.dbUpdateSecurityPolicy(ctx, update)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if update.LockoutThreshold != nil {
		s.security.LockoutThreshold = *update.LockoutThreshold
	}
	if update.RateLimitRps != nil {
		s.security.RateLimitRps = *update.RateLimitRps
	}
	if update.PasswordPolicy != nil {
		s.security.PasswordPolicy = *update.PasswordPolicy
	}
	return s.security
}

func (s *Service) ListSendingProfiles(ctx context.Context) api.SendingProfileList {
	if s.db != nil {
		return s.dbListSendingProfiles(ctx)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]api.SendingProfile, 0, len(s.sendingProfiles))
	for _, profile := range s.sendingProfiles {
		items = append(items, profile)
	}
	return api.SendingProfileList{Data: items, NextCursor: nil}
}

func (s *Service) CreateSendingProfile(ctx context.Context, req api.SendingProfileCreate) api.SendingProfile {
	if s.db != nil {
		return s.dbCreateSendingProfile(ctx, req)
	}
	now := time.Now().UTC()
	profile := api.SendingProfile{
		Id:                  newUUID(),
		Name:                req.Name,
		FromAddress:         req.FromAddress,
		CreatedAt:           now,
		UpdatedAt:           now,
		AuthEnabled:         req.AuthEnabled,
		CredentialSecretKey: req.CredentialSecretKey,
		DkimSelector:        req.DkimSelector,
		DkimSigning:         req.DkimSigning,
		Domain:              req.Domain,
		EhloHostname:        req.EhloHostname,
		EnvelopeFrom:        req.EnvelopeFrom,
	}
	if req.TransportSecurity != nil {
		ts := api.SendingProfileTransportSecurity(*req.TransportSecurity)
		profile.TransportSecurity = &ts
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.sendingProfiles[profile.Id] = profile
	return profile
}

func (s *Service) GetSendingProfile(ctx context.Context, profileID openapi_types.UUID) (api.SendingProfile, error) {
	if s.db != nil {
		return s.dbGetSendingProfile(ctx, profileID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	profile, ok := s.sendingProfiles[profileID]
	if !ok {
		return api.SendingProfile{}, ErrSendingProfileNotFound
	}
	return profile, nil
}

func (s *Service) UpdateSendingProfile(ctx context.Context, profileID openapi_types.UUID, req api.SendingProfileUpdate) (api.SendingProfile, error) {
	if s.db != nil {
		return s.dbUpdateSendingProfile(ctx, profileID, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	profile, ok := s.sendingProfiles[profileID]
	if !ok {
		return api.SendingProfile{}, ErrSendingProfileNotFound
	}
	if req.Name != nil {
		profile.Name = *req.Name
	}
	if req.FromAddress != nil {
		profile.FromAddress = *req.FromAddress
	}
	if req.AuthEnabled != nil {
		profile.AuthEnabled = req.AuthEnabled
	}
	if req.CredentialSecretKey != nil {
		profile.CredentialSecretKey = req.CredentialSecretKey
	}
	if req.DkimSelector != nil {
		profile.DkimSelector = req.DkimSelector
	}
	if req.DkimSigning != nil {
		profile.DkimSigning = req.DkimSigning
	}
	if req.Domain != nil {
		profile.Domain = req.Domain
	}
	if req.EhloHostname != nil {
		profile.EhloHostname = req.EhloHostname
	}
	if req.EnvelopeFrom != nil {
		profile.EnvelopeFrom = req.EnvelopeFrom
	}
	if req.TransportSecurity != nil {
		ts := api.SendingProfileTransportSecurity(*req.TransportSecurity)
		profile.TransportSecurity = &ts
	}
	profile.UpdatedAt = time.Now().UTC()
	s.sendingProfiles[profileID] = profile
	return profile, nil
}

func (s *Service) DeleteSendingProfile(ctx context.Context, profileID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbDeleteSendingProfile(ctx, profileID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sendingProfiles[profileID]; !ok {
		return ErrSendingProfileNotFound
	}
	delete(s.sendingProfiles, profileID)
	return nil
}

func boolPtr(v bool) *bool           { return &v }
func strPtr(v string) *string        { return &v }
func timePtr(v time.Time) *time.Time { return &v }

func randomID(prefix string) string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("settings random id: %v", err))
	}
	return fmt.Sprintf("%s-%x", prefix, buf)
}

func newUUID() openapi_types.UUID {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("settings random uuid: %v", err))
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return openapi_types.UUID(buf)
}
