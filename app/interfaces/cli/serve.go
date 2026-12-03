package cli

import (
	"context"
	"fmt"
	"net"
	"path/filepath"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/cli/ui"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	adminsettings "github.com/3a9f6a8896/kcaddy2/app/services/admin/settings"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/workers"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

// warnMgmtBindEscapes emits a process-level (Go) WARN log for each deliberate
// authless-mgmt escape in effect at boot. The Docker
// entrypoint already WARNs on stderr before the process starts; this ensures
// the same signal lands in the structured application log regardless of how
// kcaddy-mgt is launched (Docker, bare metal, tests).
func warnMgmtBindEscapes(logger *zap.Logger, host string, allowPublicMgmtLogs, allowPublicMgmtControl bool) {
	if logger == nil {
		return
	}
	if !config.IsLoopbackListenHost(host) {
		logger.Warn(
			"authless mgmt bind escape in effect (D072): non-loopback listen allowed via KCADDY_MGMT_ALLOW_NON_LOOPBACK=1; mgmt routes are reachable non-loopback",
			zap.String("server.host", host),
		)
	}
	if allowPublicMgmtLogs {
		logger.Warn(
			"live mgmt logs escape in effect (D078): server.allow_public_mgmt_logs=true exposes GET /api/v1/mgmt/logs PII bodies (remote_ip, user_agent, referrer) and GET /api/v1/mgmt/signatures catalog PII non-loopback",
		)
	}
	if config.MgmtFsMutationsEscapeActive(host) {
		logger.Warn(
			"mgmt FS mutation bind escape in effect (PL-057 P16): KCADDY_MGMT_ALLOW_FS_MUTATIONS=1 allows destructive /mgmt/files* mutations on non-loopback listen",
			zap.String("server.host", host),
		)
	}
	if allowPublicMgmtControl {
		logger.Warn(
			"mgmt config control escape in effect (PL-056): server.allow_public_mgmt_control=true exposes kcaddy.yaml rewrite, caddy stop/restart/reload, and signatures catalog writes non-loopback",
		)
	}
}

// bootstrapAdmin applies the auth_mode split: team mode keeps the
// existing SeedDevAccounts + EnsureAdminUser behavior unchanged; solo mode
// skips SeedDevAccounts entirely, forces a password change on a generated
// admin password, and writes that password to a 0600 bootstrap file next to
// the resolved config path instead of stdout.
func bootstrapAdmin(ctx context.Context, cfg *config.Config, result *config.LoadResult, db *store.DB, cmd *cobra.Command) error {
	if cfg.AuthMode == config.AuthModeSolo {
		bootstrapPath := filepath.Join(filepath.Dir(result.Path), "admin-bootstrap.txt")
		if err := store.EnsureAdminUserWithOptions(ctx, db, cmd.ErrOrStderr(), store.AdminBootstrapOptions{
			RequirePasswordChange: true,
			BootstrapFilePath:     bootstrapPath,
		}); err != nil {
			return fmt.Errorf("db admin bootstrap (solo): %w", err)
		}
		return nil
	}

	if err := store.SeedDevAccounts(ctx, db); err != nil {
		return fmt.Errorf("db seed dev accounts: %w", err)
	}
	if err := store.EnsureAdminUser(ctx, db, cmd.ErrOrStderr()); err != nil {
		return fmt.Errorf("db admin bootstrap: %w", err)
	}
	return nil
}

func newServeCmd(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start probes, API, and embedded Console on one listener",
		Long:  "Load kcaddy.yaml, start the HTTP listener (default :7770), and expose /livez, /readyz, /healthz, /metrics, /api/v1, and the embedded Console SPA.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := config.Load(*configPath)
			if err != nil {
				return err
			}

			if result.Generated {
				ui.PrintInfo(cmd.ErrOrStderr(), "created default config at %s", ui.StyleCLIFlagValue(result.Path))
			}

			if err := config.CheckAuthlessMgmtBind(result.Config.Server.Host); err != nil {
				return err
			}
			// The opt-in DEV console listener serves the same authless mgmt API:
			// its bind host passes the same check.
			if devAddr := result.Config.DevConsoleAddress(); devAddr != "" {
				devHost, _, err := net.SplitHostPort(devAddr)
				if err != nil {
					return fmt.Errorf("dev_console.bind %q: %w", devAddr, err)
				}
				if err := config.CheckAuthlessMgmtBind(devHost); err != nil {
					return fmt.Errorf("dev_console.bind: %w", err)
				}
			}

			addr := result.Config.Address()
			ui.PrintInfo(cmd.ErrOrStderr(), "starting server on %s", ui.StyleAccent(addr))
			ui.PrintInfo(cmd.ErrOrStderr(), "Console: http://%s/  (probes + API + SPA)", ui.StyleAccent(addr))

			logger, err := httpapi.NewLogger(result.Config.Log.Level)
			if err != nil {
				return fmt.Errorf("init logger: %w", err)
			}
			defer func() { _ = logger.Sync() }()

			cfg := result.Config
			warnMgmtBindEscapes(logger, cfg.Server.Host, cfg.Server.AllowPublicMgmtLogs, cfg.Server.AllowPublicMgmtControl)
			ctx := cmd.Context()

			if cfg.Database.URL != "" {
				// kcaddy-mgt is Postgres+River only — refuse to boot against
				// any other engine. Fail-closed, not a warning.
				if err := store.RequirePostgresDSN(cfg.Database.URL); err != nil {
					return err
				}

				if cfg.Database.MigrateOnStart {
					if err := store.Migrate(ctx, cfg.Database.URL); err != nil {
						return fmt.Errorf("db migrate: %w", err)
					}
				}

				maxConns := cfg.Database.MaxConns
				if maxConns <= 0 {
					maxConns = 10
				}
				db, err := store.Open(ctx, cfg.Database.URL, maxConns)
				if err != nil {
					return fmt.Errorf("db open: %w", err)
				}

				if err := bootstrapAdmin(ctx, cfg, result, db, cmd); err != nil {
					return err
				}

				if _, err := workers.Start(ctx, db); err != nil {
					return fmt.Errorf("workers start: %w", err)
				}

				auth.ConfigureSecretRegistry(db)
				settingsSvc := adminsettings.NewDBService(db, result, nil) // WS hub wired in httpapi.NewWithStore
				workers.SetJobHandlers(settingsSvc.PerformConfigReload, settingsSvc.PerformSecretRotate)

				server := httpapi.NewWithStore(cfg, result, logger, db)
				if svc := server.Signatures(); svc != nil {
					workers.SetSignatureHandlers(
						func(ctx context.Context) error {
							_, err := svc.TailOnce(ctx)
							return err
						},
						svc.RetainOnce,
					)
				}
				return server.Run(ctx)
			}

			server := httpapi.New(cfg, logger)
			workers.LogSkip()
			return server.Run(ctx)
		},
	}
}
