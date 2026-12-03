// Package token manages RS256 JWT access tokens and HTTP cookie name constants.
// It has zero imports of app/{services,interfaces,core,workers} (platform-no-app).
package token

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Cookie name constants shared by HTTP adapters and WS handlers.
const (
	AccessTokenCookie = "kcaddy_access"
	RememberMeCookie  = "kcaddy_remember_me"
)

// privateKeyLoader is an optional callback for loading the JWT PEM from an
// external store (encrypted settings registry). Injected via SetPrivateKeyLoader.
var privateKeyLoader func() (string, error)

// SetPrivateKeyLoader injects a callback that loads the JWT private key PEM
// from an external source. Must be called before the first SignAccessToken call.
func SetPrivateKeyLoader(fn func() (string, error)) {
	privateKeyLoader = fn
}

var (
	jwtKeyOnce sync.Once
	jwtPrivate *rsa.PrivateKey
	jwtPublic  *rsa.PublicKey
	jwtSource  string
)

// JWTKeySource reports how the signing key was loaded (env, registry, or ephemeral).
func JWTKeySource() string {
	jwtKeys()
	return jwtSource
}

func jwtKeys() (*rsa.PrivateKey, *rsa.PublicKey) {
	jwtKeyOnce.Do(func() {
		if pemStr := os.Getenv("KCADDY_JWT_PRIVATE_KEY"); pemStr != "" {
			priv, err := ParseRSAPrivateKeyPEM([]byte(pemStr))
			if err != nil {
				panic(fmt.Sprintf("token: jwt pem: %v", err))
			}
			jwtPrivate = priv
			jwtPublic = &priv.PublicKey
			jwtSource = "env"
			slog.Info("jwt signing key loaded", slog.String("source", jwtSource))
			return
		}
		if privateKeyLoader != nil {
			if pemStr, err := privateKeyLoader(); err == nil && pemStr != "" {
				priv, err := ParseRSAPrivateKeyPEM([]byte(pemStr))
				if err != nil {
					panic(fmt.Sprintf("token: jwt registry pem: %v", err))
				}
				jwtPrivate = priv
				jwtPublic = &priv.PublicKey
				jwtSource = "registry"
				slog.Info("jwt signing key loaded", slog.String("source", jwtSource))
				return
			}
		}
		if os.Getenv("KCADDY_ENV") == "production" {
			panic("token: JWT signing key required (KCADDY_JWT_PRIVATE_KEY or JWT_SECRET registry)")
		}
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(fmt.Sprintf("token: jwt key: %v", err))
		}
		jwtPrivate = key
		jwtPublic = &key.PublicKey
		jwtSource = "ephemeral"
		slog.Info("jwt signing key loaded", slog.String("source", jwtSource))
	})
	return jwtPrivate, jwtPublic
}

// ParseRSAPrivateKeyPEM parses PKCS1 or PKCS8 RSA private key PEM.
func ParseRSAPrivateKeyPEM(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("invalid PEM block")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("PEM is not RSA private key")
	}
	return key, nil
}

type accessClaims struct {
	jwt.RegisteredClaims
	SessionID string   `json:"sid"`
	Roles     []string `json:"roles,omitempty"`
}

// SignAccessToken issues an RS256 JWT access token for a session.
func SignAccessToken(userID uuid.UUID, sessionID uuid.UUID, roles []string, expires time.Time) (string, error) {
	priv, _ := jwtKeys()
	claims := accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ExpiresAt: jwt.NewNumericDate(expires),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		},
		SessionID: sessionID.String(),
		Roles:     roles,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	return tok.SignedString(priv)
}

// ParseAccessToken validates an RS256 JWT and returns the subject user ID and session ID.
func ParseAccessToken(tokenStr string) (userID uuid.UUID, sessionID uuid.UUID, err error) {
	_, pub := jwtKeys()
	parsed, err := jwt.ParseWithClaims(tokenStr, &accessClaims{}, func(t *jwt.Token) (interface{}, error) {
		if t.Method != jwt.SigningMethodRS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return pub, nil
	})
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	claims, ok := parsed.Claims.(*accessClaims)
	if !ok || !parsed.Valid {
		return uuid.Nil, uuid.Nil, fmt.Errorf("invalid token claims")
	}
	userID, err = uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	sessionID, err = uuid.Parse(claims.SessionID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return userID, sessionID, nil
}
