package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// ErrCeremonyExpired is returned by FinishPasskeyRegistration when the WebAuthn session
// is not found (already consumed or past its 5-minute TTL). The frontend should send the
// user back to step 1 to begin a fresh ceremony.
var ErrCeremonyExpired = errors.New("webauthn: ceremony session expired or not found")

func BeginPasskeyRegistration(ctx context.Context, q gen.Querier, userID uuid.UUID, alias string) (map[string]any, uuid.UUID, error) {
	user, err := loadWebAuthnUser(ctx, q, userID, alias)
	if err != nil {
		return nil, uuid.Nil, err
	}
	creation, session, err := webAuthn().BeginRegistration(user)
	if err != nil {
		return nil, uuid.Nil, err
	}
	sessionID := uuid.New()
	if err := storeWebAuthnSession(ctx, q, sessionID, userID, "register", session); err != nil {
		return nil, uuid.Nil, err
	}
	opts, err := credentialCreationToMap(creation)
	if err != nil {
		return nil, uuid.Nil, err
	}
	return opts, sessionID, nil
}

func FinishPasskeyRegistration(ctx context.Context, q gen.Querier, userID uuid.UUID, alias string, sessionID uuid.UUID, credential map[string]any) error {
	user, err := loadWebAuthnUser(ctx, q, userID, alias)
	if err != nil {
		return err
	}
	session, err := loadWebAuthnSession(ctx, q, sessionID, userID)
	if err != nil {
		return ErrCeremonyExpired
	}
	body, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(body))
	if err != nil {
		return err
	}
	cred, err := webAuthn().CreateCredential(user, session, parsed)
	if err != nil {
		return err
	}
	credID, _ := uuid.NewV7()
	credNow := time.Now().UTC()
	_, err = q.InsertWebAuthnCredential(ctx, gen.InsertWebAuthnCredentialParams{
		ID:           credID,
		UserID:       userID,
		CredentialID: store.Base64Bytes(cred.ID),
		PublicKey:    store.Base64Bytes(cred.PublicKey),
		SignCount:    int64(cred.Authenticator.SignCount),
		Aaguid:       store.Base64Bytes(cred.Authenticator.AAGUID),
		CreatedAt:    credNow,
		UpdatedAt:    credNow,
	})
	if err != nil {
		return err
	}
	return q.DeleteWebAuthnSession(ctx, sessionID)
}

func beginPasskeyLoginChallenge(ctx context.Context, q gen.Querier, userID uuid.UUID, alias string, challengeID uuid.UUID) (*api.PasskeyAuthOptions, error) {
	user, err := loadWebAuthnUser(ctx, q, userID, alias)
	if err != nil {
		return nil, err
	}
	if len(user.credentials) == 0 {
		return nil, errors.New("no passkey credentials")
	}
	assertion, session, err := webAuthn().BeginLogin(user)
	if err != nil {
		return nil, err
	}
	if err := storeWebAuthnSession(ctx, q, challengeID, userID, "login", session); err != nil {
		return nil, err
	}
	opts, err := credentialAssertionToMap(assertion)
	if err != nil {
		return nil, err
	}
	return &api.PasskeyAuthOptions{PublicKey: opts}, nil
}

func validatePasskeyLogin(ctx context.Context, q gen.Querier, userID uuid.UUID, alias string, sessionID uuid.UUID, assertion *map[string]interface{}) bool {
	if assertion == nil {
		return false
	}
	if mock, ok := (*assertion)["mock"].(bool); ok && mock {
		return false
	}
	user, err := loadWebAuthnUser(ctx, q, userID, alias)
	if err != nil || len(user.credentials) == 0 {
		return false
	}
	session, err := loadWebAuthnSession(ctx, q, sessionID, userID)
	if err != nil {
		return false
	}
	body, err := json.Marshal(assertion)
	if err != nil {
		return false
	}
	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(body))
	if err != nil {
		return false
	}
	cred, err := webAuthn().ValidateLogin(user, session, parsed)
	if err != nil {
		return false
	}
	_ = q.UpdateWebAuthnCredentialSignCount(ctx, gen.UpdateWebAuthnCredentialSignCountParams{
		UserID:       userID,
		CredentialID: store.Base64Bytes(cred.ID),
		SignCount:    int64(cred.Authenticator.SignCount),
		UpdatedAt:    time.Now().UTC(),
	})
	_ = q.DeleteWebAuthnSession(ctx, sessionID)
	return true
}

func storeWebAuthnSession(ctx context.Context, q gen.Querier, sessionID, userID uuid.UUID, kind string, session *webauthn.SessionData) error {
	sessionJSON, err := json.Marshal(session)
	if err != nil {
		return err
	}
	sessNow := time.Now().UTC()
	return q.UpsertWebAuthnSession(ctx, gen.UpsertWebAuthnSessionParams{
		ID:          sessionID,
		UserID:      userID,
		Kind:        kind,
		SessionData: sessionJSON,
		ExpiresAt:   sessNow.Add(5 * time.Minute),
		CreatedAt:   sessNow,
	})
}

func loadWebAuthnSession(ctx context.Context, q gen.Querier, sessionID, userID uuid.UUID) (webauthn.SessionData, error) {
	row, err := q.GetWebAuthnSession(ctx, gen.GetWebAuthnSessionParams{
		ID:     sessionID,
		UserID: userID,
		Now:    time.Now(),
	})
	if err != nil {
		return webauthn.SessionData{}, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(row.SessionData, &session); err != nil {
		return webauthn.SessionData{}, err
	}
	return session, nil
}

// credentialCreationToMap serializes only the inner PublicKeyCredentialCreationOptions
// (creation.Response), NOT the outer CredentialCreation wrapper. The wrapper has
// json:"publicKey" which would produce {"publicKey":{…}}, but @simplewebauthn/browser
// startRegistration({optionsJSON}) expects the inner options directly.
func credentialCreationToMap(creation *protocol.CredentialCreation) (map[string]any, error) {
	raw, err := json.Marshal(creation.Response)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// credentialAssertionToMap serializes only the inner PublicKeyCredentialRequestOptions
// (assertion.Response), not the outer wrapper. Same rationale as credentialCreationToMap.
func credentialAssertionToMap(assertion *protocol.CredentialAssertion) (map[string]any, error) {
	raw, err := json.Marshal(assertion.Response)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
