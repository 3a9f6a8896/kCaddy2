// Package caddydcli builds the `kcaddy caddy run` Caddy-daemon command.
// Depguard: may import services (caddycompile, caddyproc, caddyops) — unlike
// agentcli/clientcli. Local control UDS is caddyd.sock (distinct from agent.sock).
package caddydcli

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/caddydcli/control"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyops"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

// Version is the Caddy daemon version reported on caddyd.sock. Overridable at build time later.
var Version = "v0.1.0"

// NewRunCmd builds `kcaddy caddy run` (Caddy daemon entry). The assembler
// attaches it to the client-owned `caddy` group.
func NewRunCmd() *cobra.Command {
	control.Version = Version
	var (
		configPath      string
		caddyBin        string
		enforcePeerCred bool
	)
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Start Caddy subprocess and local control on caddyd.sock",
		Long: "Builds kcaddy.yaml, starts stock caddy, and serves control API on " +
			"$XDG_RUNTIME_DIR/kcaddy/caddyd.sock (reload/status/stop/effective-config). " +
			"Distinct from the agent's agent.sock.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if configPath == "" {
				return fmt.Errorf("--config is required")
			}
			logger, err := zap.NewProduction()
			if err != nil {
				logger = zap.NewNop()
			}
			defer func() { _ = logger.Sync() }()

			daemon, err := control.NewDaemon(configPath, caddyBin)
			if err != nil {
				return err
			}

			ops, opsErr := caddyops.OpenDefault(cmd.Context())
			if opsErr != nil {
				logger.Warn("caddyops store unavailable; reload events not persisted", zap.Error(opsErr))
			} else {
				defer func() { _ = ops.Close() }()
				daemon.Ops = ops
				if id, idErr := ops.EnsureDaemonInstance(cmd.Context(), daemon.ConfigPath, Version, 0); idErr != nil {
					logger.Warn("caddyops daemon instance", zap.Error(idErr))
				} else {
					daemon.OpsDaemonID = id
				}
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			if err := daemon.Start(ctx); err != nil {
				return fmt.Errorf("start daemon: %w", err)
			}
			defer func() { _ = daemon.Stop(0) }()

			// CRS hit deriver + retain_days sweeper (independent of caddyproc).
			go globallogger.RunDaemonJobs(ctx, globallogger.DaemonJobsOptions{
				ConfigPath: configPath,
				Logger:     logger,
			})

			sock, _ := control.ResolveSocketPath()
			fmt.Fprintf(cmd.OutOrStdout(), "kcaddyd control listening on unix://%s\n", sock)
			return control.NewServer(daemon, logger).Serve(ctx, enforcePeerCred)
		},
	}
	cmd.Flags().StringVar(&configPath, "config", "", "path to kcaddy.yaml")
	cmd.Flags().StringVar(&caddyBin, "caddy-bin", "", "absolute path to caddy binary (default: LookPath)")
	cmd.Flags().BoolVar(&enforcePeerCred, "peer-cred", true, "enforce SO_PEERCRED uid match (Linux)")
	return cmd
}
