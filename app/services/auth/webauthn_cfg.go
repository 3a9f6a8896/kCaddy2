package auth

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

var (
	webAuthnOnce sync.Once
	webAuthnInst *webauthn.WebAuthn
)

func webAuthn() *webauthn.WebAuthn {
	webAuthnOnce.Do(func() {
		rpID := os.Getenv("KCADDY_WEBAUTHN_RP_ID")
		if rpID == "" {
			rpID = "localhost"
		}
		origins := []string{"http://localhost:5173", "http://127.0.0.1:5173", "http://localhost:8080"}
		if raw := os.Getenv("KCADDY_WEBAUTHN_ORIGINS"); raw != "" {
			origins = strings.Split(raw, ",")
		}
		wa, err := webauthn.New(&webauthn.Config{
			RPDisplayName: "kcaddy",
			RPID:          rpID,
			RPOrigins:     origins,
		})
		if err != nil {
			panic(fmt.Sprintf("auth: webauthn config: %v", err))
		}
		webAuthnInst = wa
	})
	return webAuthnInst
}

type webAuthnUser struct {
	id          uuid.UUID
	name        string
	displayName string
	credentials []webauthn.Credential
}

func (u webAuthnUser) WebAuthnID() []byte                         { return u.id[:] }
func (u webAuthnUser) WebAuthnName() string                       { return u.name }
func (u webAuthnUser) WebAuthnDisplayName() string                { return u.displayName }
func (u webAuthnUser) WebAuthnIcon() string                       { return "" }
func (u webAuthnUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func loadWebAuthnUser(ctx context.Context, q gen.Querier, userID uuid.UUID, alias string) (webAuthnUser, error) {
	rows, err := q.ListWebAuthnCredentialsByUserID(ctx, userID)
	if err != nil {
		return webAuthnUser{}, err
	}
	creds := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		creds = append(creds, webauthn.Credential{
			ID:              []byte(row.CredentialID),
			PublicKey:       []byte(row.PublicKey),
			AttestationType: "none",
			Authenticator: webauthn.Authenticator{
				SignCount: uint32(row.SignCount),
			},
		})
	}
	return webAuthnUser{
		id:          userID,
		name:        alias,
		displayName: alias,
		credentials: creds,
	}, nil
}
