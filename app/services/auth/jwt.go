package auth

import (
	"crypto/rsa"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/token"
	"github.com/google/uuid"
)

// JWTKeySource reports how the signing key was loaded.
func JWTKeySource() string { return token.JWTKeySource() }

// ParseRSAPrivateKeyPEM parses PKCS1 or PKCS8 RSA private key PEM.
func ParseRSAPrivateKeyPEM(pemBytes []byte) (*rsa.PrivateKey, error) {
	return token.ParseRSAPrivateKeyPEM(pemBytes)
}

// SignAccessToken issues an RS256 JWT for a session.
func SignAccessToken(userID, sessionID uuid.UUID, roles []string, expires time.Time) (string, error) {
	return token.SignAccessToken(userID, sessionID, roles, expires)
}

// ParseAccessToken validates RS256 JWT and returns subject user ID and session ID.
func ParseAccessToken(tokenStr string) (uuid.UUID, uuid.UUID, error) {
	return token.ParseAccessToken(tokenStr)
}
