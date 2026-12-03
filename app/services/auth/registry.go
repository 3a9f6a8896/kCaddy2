package auth

import (
	"context"
	"fmt"

	"github.com/3a9f6a8896/kcaddy2/app/platform/token"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
)

const JWTSecretRegistryKey = "JWT_SECRET"

var registryDB *store.DB

// ConfigureSecretRegistry enables loading JWT PEM from encrypted settings_secret_values.
func ConfigureSecretRegistry(db *store.DB) {
	registryDB = db
	token.SetPrivateKeyLoader(loadJWTPrivateKeyPEMFromRegistry)
}

func loadJWTPrivateKeyPEMFromRegistry() (string, error) {
	if registryDB == nil {
		return "", fmt.Errorf("registry unavailable")
	}
	row, err := registryDB.Q().GetSecretValue(context.Background(), JWTSecretRegistryKey)
	if err != nil {
		return "", err
	}
	return DecryptSecret(row.ValueEncrypted)
}
