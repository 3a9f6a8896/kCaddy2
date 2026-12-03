package store

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// argon2id parameters aligned with OWASP recommendations (security-audit-framework §3.5).
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // 64 MiB
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16
)

// HashPassword returns an argon2id hash string for storage.
// Format: $argon2id$v=19$m=65536,t=3,p=4$<salt_b64>$<hash_b64>
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("store: argon2id salt: %w", err)
	}

	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword checks a plaintext password against a stored argon2id hash string.
// Returns nil on match, ErrPasswordMismatch otherwise.
func VerifyPassword(password, encodedHash string) error {
	salt, hash, params, err := decodeHash(encodedHash)
	if err != nil {
		return fmt.Errorf("store: decode hash: %w", err)
	}

	check := argon2.IDKey([]byte(password), salt,
		params[0], params[1], uint8(params[2]), uint32(len(hash)))

	if subtle.ConstantTimeCompare(hash, check) != 1 {
		return ErrPasswordMismatch
	}
	return nil
}

// ErrPasswordMismatch is returned when the provided password does not match the hash.
var ErrPasswordMismatch = fmt.Errorf("store: password mismatch")

func decodeHash(encoded string) (salt, hash []byte, params []uint32, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return nil, nil, nil, fmt.Errorf("invalid hash format")
	}

	var m, t, p uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return nil, nil, nil, fmt.Errorf("parse hash params: %w", err)
	}

	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return nil, nil, nil, fmt.Errorf("decode salt: %w", err)
	}
	hash, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return nil, nil, nil, fmt.Errorf("decode hash: %w", err)
	}
	return salt, hash, []uint32{t, m, p}, nil
}
