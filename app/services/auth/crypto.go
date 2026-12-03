package auth

import "github.com/3a9f6a8896/kcaddy2/app/platform/crypto"

// EncryptSecret encrypts a secret for storage at rest.
func EncryptSecret(plain string) (string, error) { return crypto.EncryptSecret(plain) }

// DecryptSecret decrypts a stored secret.
func DecryptSecret(encoded string) (string, error) { return crypto.DecryptSecret(encoded) }
