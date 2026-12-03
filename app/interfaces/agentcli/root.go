// Package agentcli builds the `kcaddy agent run` command (agent daemon).
// Depguard: may import contract + platform only (not core/services/http/workers),
// and must not import kcaddycli.
package agentcli

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/agentcli/local"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

// NewRunCmd builds `kcaddy agent run`, which binds the local control Unix domain
// socket under $XDG_RUNTIME_DIR/kcaddy and serves /local/v1/health|version|
// status and, when KCADDY_MGT_URL/KCADDY_AGENT_TOKEN are set, also
// dials management over the outbound agent WebSocket — both run
// concurrently under the same interrupt-driven lifecycle.
func NewRunCmd() *cobra.Command {
	var enforcePeerCred bool
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Start the local control listener and (if configured) phone home to management",
		Long: "Binds the kcaddy agent local control API on a Unix domain socket under " +
			"$XDG_RUNTIME_DIR/kcaddy (agent.sock) and serves /local/v1/health|version|status " +
			"until interrupted. When KCADDY_MGT_URL and KCADDY_AGENT_TOKEN are set, " +
			"also connects to management over the outbound agent WebSocket for the " +
			"duration of the run.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := local.ResolveSocketPath()
			if err != nil {
				return fmt.Errorf("resolve local control socket path: %w", err)
			}

			logger, err := zap.NewProduction()
			if err != nil {
				logger = zap.NewNop()
			}
			defer func() { _ = logger.Sync() }()

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			localStore, err := openLocalStore(ctx)
			if err != nil {
				return err
			}
			defer func() { _ = localStore.Close() }()

			waitTransport, hasTransport := startTransport(ctx, logger, localStore)

			fmt.Fprintf(cmd.OutOrStdout(), "kcaddy-agent local control listening on unix://%s\n", path)
			serveErr := local.NewServer(logger).Serve(ctx, path, enforcePeerCred)

			stop() // ensure the transport goroutine also unwinds if Serve returned early
			if hasTransport {
				if transportErr := waitTransport(); transportErr != nil && serveErr == nil {
					serveErr = transportErr
				}
			}
			return serveErr
		},
	}
	cmd.Flags().BoolVar(&enforcePeerCred, "peer-cred", true,
		"enforce SO_PEERCRED uid match on local control connections (Linux only)")
	return cmd
}
