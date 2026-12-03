package auth

import (
	"encoding/base32"
	"fmt"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// GenerateTOTPForUser returns a TOTP key with a canonical otpauth URL for the account.
func GenerateTOTPForUser(accountName string) (*otp.Key, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "kcaddy",
		AccountName: accountName,
	})
	if err != nil {
		return nil, fmt.Errorf("totp generate: %w", err)
	}
	return key, nil
}

// GenerateTOTPSecret returns a new base32 secret suitable for otpauth URIs.
func GenerateTOTPSecret() (string, error) {
	key, err := GenerateTOTPForUser("user")
	if err != nil {
		return "", err
	}
	return key.Secret(), nil
}

// TOTPKeyFromSecret rebuilds a provisioning key from a stored base32 secret.
func TOTPKeyFromSecret(accountName, secretBase32 string) (*otp.Key, error) {
	secretBytes, err := decodeBase32Secret(secretBase32)
	if err != nil {
		return nil, fmt.Errorf("totp decode secret: %w", err)
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "kcaddy",
		AccountName: accountName,
		Secret:      secretBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("totp key from secret: %w", err)
	}
	return key, nil
}

func decodeBase32Secret(secretBase32 string) ([]byte, error) {
	normalized := strings.ToUpper(strings.TrimSpace(secretBase32))
	normalized = strings.ReplaceAll(normalized, " ", "")
	decoders := []func(string) ([]byte, error){
		func(s string) ([]byte, error) {
			return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
		},
		func(s string) ([]byte, error) {
			return base32.StdEncoding.DecodeString(s)
		},
	}
	for _, decode := range decoders {
		secretBytes, err := decode(normalized)
		if err == nil {
			return secretBytes, nil
		}
	}
	return nil, fmt.Errorf("invalid base32 secret")
}

// ValidateTOTPForAccount validates a code against a stored base32 secret using the
// same canonical key encoding as enrollment QR generation.
func ValidateTOTPForAccount(accountName, secretBase32, code string) bool {
	key, err := TOTPKeyFromSecret(accountName, secretBase32)
	if err != nil {
		return false
	}
	return ValidateTOTP(key.Secret(), code)
}

// NormalizeTOTPCode strips whitespace and keeps digits only.
func NormalizeTOTPCode(code string) string {
	var b strings.Builder
	for _, r := range code {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidateTOTP checks a code against a base32 secret with ±2 window (clock skew).
func ValidateTOTP(secret, code string) bool {
	code = NormalizeTOTPCode(code)
	if len(code) != otp.DigitsSix.Length() {
		return false
	}
	ok, err := totp.ValidateCustom(code, secret, time.Now().UTC(), totp.ValidateOpts{
		Period:    30,
		Skew:      3,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && ok
}
