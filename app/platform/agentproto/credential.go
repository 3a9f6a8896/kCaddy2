package agentproto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
)

// Per-agent token credentials: the server stores HashToken's output only
// — never the raw token. HMAC-SHA256 + pepper is deliberately fast (not argon2id):
// agent tokens are high-entropy random secrets, not user-chosen passwords, so there is
// no offline-guessing risk to slow down, and verification happens on every WS upgrade.
//
// Nothing in this file logs a raw token; callers must not either (hygiene).

// GenerateToken returns a new high-entropy hex-encoded agent token (32 random bytes).
func GenerateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("agentproto: generate token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// HashToken returns the HMAC-SHA256(pepper, token) hex digest for at-rest storage.
func HashToken(token, pepper string) string {
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyTokenHash reports whether token hashes (with pepper) to the stored digest,
// using a constant-time comparison to avoid timing side channels.
func VerifyTokenHash(token, pepper, storedHash string) bool {
	got := HashToken(token, pepper)
	return subtle.ConstantTimeCompare([]byte(got), []byte(storedHash)) == 1
}

// GenerateChallenge returns a fresh single-use hex nonce for the hello handshake.
func GenerateChallenge() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("agentproto: generate challenge: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// ComputeProof binds challenge to the raw token: HMAC-SHA256(key=token, message=challenge).
// The agent (which always holds its raw token) computes this to answer the server's
// challenge. The server verifies with the same raw token — held only transiently in
// memory for the duration of the upgrade request that already presented it via the
// Authorization header, never persisted or logged (see agentws.Registry.Authenticate).
func ComputeProof(token, challenge string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte(challenge))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyProof reports whether proof matches ComputeProof(token, challenge) in constant time.
func VerifyProof(token, challenge, proof string) bool {
	want := ComputeProof(token, challenge)
	return subtle.ConstantTimeCompare([]byte(want), []byte(proof)) == 1
}
