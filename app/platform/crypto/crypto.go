// Package crypto provides AES-256-GCM symmetric encryption for secrets at rest.
// It has zero imports of app/{services,interfaces,core,workers} (platform-no-app).
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"sync"
)

var (
	aeadOnce sync.Once
	aead     cipher.AEAD
)

func secretAEAD() cipher.AEAD {
	aeadOnce.Do(func() {
		raw := os.Getenv("KCADDY_CRYPTO_KEY")
		if len(raw) < 32 {
			if os.Getenv("KCADDY_ENV") == "production" {
				panic("crypto: KCADDY_CRYPTO_KEY must be set in production")
			}
			buf := make([]byte, 32)
			if _, err := io.ReadFull(rand.Reader, buf); err != nil {
				panic(fmt.Sprintf("crypto: key: %v", err))
			}
			raw = string(buf)
		}
		key := []byte(raw[:32])
		block, err := aes.NewCipher(key)
		if err != nil {
			panic(err)
		}
		a, err := cipher.NewGCM(block)
		if err != nil {
			panic(err)
		}
		aead = a
	})
	return aead
}

// EncryptSecret encrypts a plaintext secret (e.g. TOTP seed) for storage at rest.
func EncryptSecret(plain string) (string, error) {
	gcm := secretAEAD()
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// DecryptSecret decrypts a stored secret.
func DecryptSecret(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	gcm := secretAEAD()
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
