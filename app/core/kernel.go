// Package core wires the framework's service implementations into ports and
// exposes the Kernel — the single seam an application registers against.
package core

import (
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/admin/engagement"
	adminlogs "github.com/3a9f6a8896/kcaddy2/app/services/admin/logs"
	"github.com/3a9f6a8896/kcaddy2/app/services/admin/settings"
	"github.com/3a9f6a8896/kcaddy2/app/services/admin/users"
	"github.com/3a9f6a8896/kcaddy2/app/services/apikeys"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/3a9f6a8896/kcaddy2/app/services/profile"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
)

// Compile-time proof that implementations satisfy ports.
var (
	_ port.Auth            = (*auth.Service)(nil)
	_ port.Profile         = (*profile.Service)(nil)
	_ port.AdminSettings   = (*settings.Service)(nil)
	_ port.AdminUsers      = (*users.Service)(nil)
	_ port.AdminLogs       = (*adminlogs.Service)(nil)
	_ port.AdminEngagement = (*engagement.Service)(nil)
	_ port.APIKeys         = (*apikeys.Service)(nil)
)

// Kernel holds the framework's services exposed as ports.
type Kernel struct {
	Auth            port.Auth
	Profile         port.Profile
	AdminSettings   port.AdminSettings
	AdminUsers      port.AdminUsers
	AdminLogs       port.AdminLogs
	AdminEngagement port.AdminEngagement
	APIKeys         port.APIKeys
}

// Bootstrap builds the core services as ports. A nil db selects in-memory mode.
func Bootstrap(db *store.DB) *Kernel {
	if db != nil {
		return &Kernel{
			Auth:            auth.NewDBService(db),
			Profile:         profile.NewDBService(db, nil),
			AdminSettings:   settings.NewDBService(db, nil, nil),
			AdminUsers:      users.NewDBService(db, nil),
			AdminLogs:       adminlogs.NewDBService(db, nil),
			AdminEngagement: engagement.NewDBService(db, nil),
			APIKeys:         apikeys.NewDBService(db),
		}
	}
	return &Kernel{
		Auth:            auth.NewMemoryService(),
		Profile:         profile.NewService(),
		AdminSettings:   settings.NewService(),
		AdminUsers:      users.NewService(),
		AdminLogs:       adminlogs.NewService(),
		AdminEngagement: engagement.NewService(),
		APIKeys:         apikeys.NewDBService(nil),
	}
}
