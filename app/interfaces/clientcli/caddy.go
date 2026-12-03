package clientcli

import (
	"context"
	"fmt"
	"io"

	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/spf13/cobra"
)

var caddyUDS = caddydclient.New()

// newCaddyCmd builds `kcaddy caddy` — Caddy daemon control over caddyd.sock.
// Distinct from bare `kcaddy status` (agent.sock). No services imports.
func newCaddyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "caddy",
		Short: "Caddy daemon: run, status, start, reload, restart, stop, processes",
		Long: "Talks to kcaddyd on $XDG_RUNTIME_DIR/kcaddy/caddyd.sock. " +
			"Does not use agent.sock — see `kcaddy status` for agent health.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newCaddyStatusCmd())
	cmd.AddCommand(newCaddyStartCmd())
	cmd.AddCommand(newCaddyReloadCmd())
	cmd.AddCommand(newCaddyRestartCmd())
	cmd.AddCommand(newCaddyStopCmd())
	cmd.AddCommand(newCaddyProcessesCmd())
	return cmd
}

func newCaddyStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show kcaddyd / Caddy subprocess status via caddyd.sock",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return caddyStatus(cmd.Context(), cmd.OutOrStdout())
		},
	}
}

func newCaddyStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start Caddy subprocess via caddyd.sock",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return caddyStart(cmd.Context(), cmd.OutOrStdout())
		},
	}
}

func newCaddyReloadCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "reload",
		Short: "Rebuild and reload Caddy config via caddyd.sock",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return caddyReload(cmd.Context(), cmd.OutOrStdout(), force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "force rebuild even when config hash unchanged")
	return cmd
}

func newCaddyRestartCmd() *cobra.Command {
	var graceMs int64
	cmd := &cobra.Command{
		Use:   "restart",
		Short: "Stop then start Caddy subprocess via caddyd.sock",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return caddyRestart(cmd.Context(), cmd.OutOrStdout(), graceMs)
		},
	}
	cmd.Flags().Int64Var(&graceMs, "grace-ms", 0, "graceful stop timeout in milliseconds before restart (0 = daemon default)")
	return cmd
}

func newCaddyStopCmd() *cobra.Command {
	var graceMs int64
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop Caddy subprocess via caddyd.sock",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return caddyStop(cmd.Context(), cmd.OutOrStdout(), graceMs)
		},
	}
	cmd.Flags().Int64Var(&graceMs, "grace-ms", 0, "graceful stop timeout in milliseconds (0 = daemon default)")
	return cmd
}

func caddyStatus(ctx context.Context, out io.Writer) error {
	status, err := caddyUDS.Status(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "kcaddyd (local)\n")
	fmt.Fprintf(out, "state:           %s\n", status.State)
	fmt.Fprintf(out, "caddy_pid:       %d\n", status.CaddyPID)
	fmt.Fprintf(out, "kcaddyd_pid:     %d\n", status.KcaddydPID)
	fmt.Fprintf(out, "config_path:     %s\n", status.ConfigPath)
	fmt.Fprintf(out, "config_sha256:   %s\n", status.ConfigSHA256)
	fmt.Fprintf(out, "kcaddyd_version: %s\n", status.KcaddydVersion)
	if status.LastError != "" {
		fmt.Fprintf(out, "last_error:      %s\n", status.LastError)
	}
	return nil
}

func newCaddyProcessesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "processes",
		Short: "List kcaddyd and Caddy subprocesses via caddyd.sock",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return caddyProcesses(cmd.Context(), cmd.OutOrStdout())
		},
	}
}

func caddyStart(ctx context.Context, out io.Writer) error {
	resp, err := caddyUDS.Start(ctx)
	if err != nil {
		return err
	}
	printCaddyActionResult(out, resp)
	return nil
}

func caddyReload(ctx context.Context, out io.Writer, force bool) error {
	resp, err := caddyUDS.Reload(ctx, force)
	if err != nil {
		return err
	}
	printCaddyActionResult(out, resp)
	return nil
}

func caddyRestart(ctx context.Context, out io.Writer, graceMs int64) error {
	resp, err := caddyUDS.Restart(ctx, graceMs)
	if err != nil {
		return err
	}
	printCaddyActionResult(out, resp)
	return nil
}

func caddyStop(ctx context.Context, out io.Writer, graceMs int64) error {
	resp, err := caddyUDS.Stop(ctx, graceMs)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "status: %s\n", resp.Status)
	return nil
}

func caddyProcesses(ctx context.Context, out io.Writer) error {
	list, err := caddyUDS.Processes(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "kcaddyd_reachable: %v\n", list.KcaddydReachable)
	fmt.Fprintf(out, "metrics_available: %v\n", list.MetricsAvailable)
	if list.MetricsWarning != "" {
		fmt.Fprintf(out, "metrics_warning:   %s\n", list.MetricsWarning)
	}
	for _, p := range list.Data {
		fmt.Fprintf(out, "\n[%s]\n", p.Name)
		fmt.Fprintf(out, "pid:             %d\n", p.PID)
		if p.PPID > 0 {
			fmt.Fprintf(out, "ppid:            %d\n", p.PPID)
		}
		fmt.Fprintf(out, "running:         %v\n", p.Running)
		if p.ConfigPath != "" {
			fmt.Fprintf(out, "config_path:     %s\n", p.ConfigPath)
		}
		if p.MetricsAvailable {
			if p.State != "" {
				fmt.Fprintf(out, "state:           %s\n", p.State)
			}
			fmt.Fprintf(out, "cpu_percent:     %g\n", p.CPUPercent)
			fmt.Fprintf(out, "memory_rss_bytes: %d\n", p.MemoryRSSBytes)
			if p.Threads > 0 {
				fmt.Fprintf(out, "threads:         %d\n", p.Threads)
			}
			if p.StartedAt != "" {
				fmt.Fprintf(out, "started_at:      %s\n", p.StartedAt)
			}
		} else if p.MetricsWarning != "" {
			fmt.Fprintf(out, "metrics_warning: %s\n", p.MetricsWarning)
		}
	}
	return nil
}

func printCaddyActionResult(out io.Writer, resp caddydclient.ReloadResponse) {
	fmt.Fprintf(out, "ok:             %v\n", resp.OK)
	if resp.Rebuilt {
		fmt.Fprintf(out, "rebuilt:        %v\n", resp.Rebuilt)
	}
	fmt.Fprintf(out, "duration_ms:    %v\n", resp.DurationMs)
	if resp.ConfigSHA256 != "" {
		fmt.Fprintf(out, "config_sha256:  %s\n", resp.ConfigSHA256)
	}
}
