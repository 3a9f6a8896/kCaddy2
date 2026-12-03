package auth

import (
	"context"
	"encoding/json"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

type totpBlob struct {
	SecretEnc string `json:"secret_enc"`
}

func (s *Service) dbValidateTotp(ctx context.Context, q gen.Querier, userID uuid.UUID, code string) bool {
	rows, err := q.ListTotpDeviceSecretsByUserID(ctx, userID)
	if err != nil || len(rows) == 0 {
		return false
	}
	for _, row := range rows {
		if !row.Blob.Valid {
			continue
		}
		var meta totpBlob
		if err := json.Unmarshal(row.Blob.RawMessage, &meta); err != nil {
			continue
		}
		secret, err := DecryptSecret(meta.SecretEnc)
		if err != nil {
			continue
		}
		if ValidateTOTP(secret, code) {
			return true
		}
	}
	return false
}
