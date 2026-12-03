package mgmtsignatures

import (
	"context"

	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
)

var _ FingerprintSource = (*globallogger.Service)(nil)

// FingerprintSource is globallogger.Service.DistinctFingerprints.
type FingerprintSource interface {
	DistinctFingerprints(ctx context.Context) ([]globallogger.Fingerprint, error)
}
