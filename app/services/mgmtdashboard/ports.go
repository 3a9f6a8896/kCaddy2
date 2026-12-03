package mgmtdashboard

import (
	"context"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
)

var (
	_ ConfigReader  = (*mgmt.Service)(nil)
	_ ProcessLister = (*mgmt.Service)(nil)
	_ LogQuerier    = (*globallogger.Service)(nil)
)

// ConfigReader is *mgmt.Service.ReadConfig (YAML text only; Decode happens in Stats).
type ConfigReader interface {
	ReadConfig(ctx context.Context) (api.KcaddyConfigDocument, error)
}

// ProcessLister is *mgmt.Service.ListProcesses.
type ProcessLister interface {
	ListProcesses(ctx context.Context) (api.ProcessList, error)
}

// LogQuerier is globallogger count-only + LogDir. A nil querier is treated as ErrNotBuilt.
type LogQuerier interface {
	Count(ctx context.Context) (*globallogger.CountResult, error)
	LogDir() string
}

// Deps are the local ports Stats folds. Do not put Stats on mgmt.Service.
type Deps struct {
	Config    ConfigReader
	Processes ProcessLister
	Logs      LogQuerier
}
