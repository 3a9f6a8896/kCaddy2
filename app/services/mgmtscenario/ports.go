package mgmtscenario

import (
	"context"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
)

var _ ConfigReader = (*mgmt.Service)(nil)

// ConfigReader is *mgmt.Service.ReadConfig (YAML text only; Decode happens in the projector).
type ConfigReader interface {
	ReadConfig(ctx context.Context) (api.KcaddyConfigDocument, error)
}
