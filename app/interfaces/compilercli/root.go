// Package compilercli adds the redirector compile/validate commands (validate, build, schema, mgmt).
// It may import app/services/caddyconfig and caddycompile. Do not import this package
// from clientcli (depguard: clientcli must not import services).
package compilercli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/3a9f6a8896/kcaddy2/app/services/analytics"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/spf13/cobra"
)

// ExitError carries a process exit code for the kcaddy binary (0/1/2).
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string {
	if e.Msg != "" {
		return e.Msg
	}
	return fmt.Sprintf("exit %d", e.Code)
}

// Register adds validate, schema, mgmt, and build commands onto root.
func Register(root *cobra.Command) {
	root.AddCommand(newValidateCmd())
	root.AddCommand(newSchemaCmd())
	root.AddCommand(newMgmtCmd())
	root.AddCommand(newBuildCmd())
}

func newValidateCmd() *cobra.Command {
	var configPath string
	var format string
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate a redirector kcaddy.yaml",
		RunE: func(cmd *cobra.Command, _ []string) error {
			data, err := os.ReadFile(configPath)
			if err != nil {
				return &ExitError{Code: 2, Msg: err.Error()}
			}
			_, issues := caddyconfig.DecodeAndValidate(data)
			if len(issues) == 0 {
				if format == "json" {
					_ = json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
						"valid":  true,
						"issues": []caddyconfig.Issue{},
					})
				} else {
					fmt.Fprintln(cmd.OutOrStdout(), caddyconfig.FormatText(nil))
				}
				return nil
			}
			switch format {
			case "json":
				_ = json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
					"valid":  false,
					"issues": issues,
				})
			default:
				fmt.Fprintln(cmd.OutOrStdout(), caddyconfig.FormatText(issues))
			}
			return &ExitError{Code: 1}
		},
	}
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.Flags().StringVarP(&configPath, "config", "c", "config/kcaddy.yaml", "path to redirector kcaddy.yaml")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text|json")
	return cmd
}

func newSchemaCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "schema",
		Short: "Schema export for redirector config",
	}
	export := &cobra.Command{
		Use:   "export",
		Short: "Export JSON Schema for the implemented redirector slice",
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprint(cmd.OutOrStdout(), caddyconfig.SchemaJSON())
			return nil
		},
	}
	cmd.AddCommand(export)
	return cmd
}

func newMgmtCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mgmt",
		Short: "Fleet/compiler mgmt stubs (not the `kcaddy mgt` server)",
		Long: "kcaddy mgmt is the fleet/compiler stub home (fail-closed). The `kcaddy " +
			"mgt` group is the management server (Postgres, agent WS, Console) — it does not " +
			"implement these fleet or wizard verbs. Bare mgmt exits 2. Use mgmt analytics to " +
			"print the local DuckDB scaffold path (exit 0).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprintln(cmd.OutOrStdout(), "kcaddy mgmt: fleet management is not implemented yet")
			fmt.Fprintln(cmd.OutOrStdout(), "hint: kcaddy mgmt analytics — local analytics DB path")
			return &ExitError{Code: 2, Msg: ""}
		},
	}
	analyticsCmd := &cobra.Command{
		Use:   "analytics",
		Short: "Print local DuckDB analytics database path",
		Long: "Resolves analytics.duckdb (KCADDY_ANALYTICS_DB_PATH override). Exit 0 on success; " +
			"exit 2 when the path cannot be resolved. Scaffold only — no fleet ingestion; DuckDB " +
			"open requires -tags duckdb.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := analytics.ResolveDefaultPath()
			if err != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "kcaddy mgmt analytics: path not configured: %v\n", err)
				return &ExitError{Code: 2, Msg: err.Error()}
			}
			fmt.Fprintln(cmd.OutOrStdout(), path)
			return nil
		},
	}
	fleetCmd := &cobra.Command{
		Use:   "fleet",
		Short: "Fleet control plane (not implemented)",
		Long:  "Deferred fleet control plane. Print-only stub; exits 2. Not implemented here.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprintln(cmd.OutOrStdout(), "kcaddy mgmt fleet: not implemented (deferred)")
			return &ExitError{Code: 2, Msg: ""}
		},
	}
	wizardCmd := &cobra.Command{
		Use:   "wizard",
		Short: "Setup wizard (not implemented)",
		Long:  "Deferred TUI/web wizard. Print-only stub; exits 2. Not implemented here.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprintln(cmd.OutOrStdout(), "kcaddy mgmt wizard: not implemented (deferred)")
			return &ExitError{Code: 2, Msg: ""}
		},
	}
	analyticsCmd.SilenceErrors = true
	analyticsCmd.SilenceUsage = true
	fleetCmd.SilenceErrors = true
	fleetCmd.SilenceUsage = true
	wizardCmd.SilenceErrors = true
	wizardCmd.SilenceUsage = true
	cmd.AddCommand(analyticsCmd)
	cmd.AddCommand(fleetCmd)
	cmd.AddCommand(wizardCmd)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	return cmd
}

func newBuildCmd() *cobra.Command {
	var configPath string
	var format string
	var force bool
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Validate and emit Caddyfile tree from redirector config",
		Long: "Loads and fully validates a redirector kcaddy.yaml, then publishes " +
			"Caddyfile + helpers + sites-enabled via atomic sibling-temp swap. " +
			"Skips when .kcaddy_state matches unless --force. Exit 0 = built or skipped; " +
			"1 = validation failed (no writes); 2 = missing file, I/O, or fatal render.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := caddycompile.Build(caddycompile.Options{
				ConfigPath: configPath,
				Force:      force,
			})
			if err != nil {
				return &ExitError{Code: 2, Msg: err.Error()}
			}
			if !res.Valid || len(res.Issues) > 0 {
				switch format {
				case "json":
					_ = json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
						"valid":   false,
						"built":   false,
						"skipped": false,
						"issues":  res.Issues,
					})
				default:
					fmt.Fprintln(cmd.OutOrStdout(), caddyconfig.FormatText(res.Issues))
				}
				return &ExitError{Code: 1}
			}
			switch format {
			case "json":
				payload := map[string]any{
					"valid":  true,
					"built":  res.Built,
					"issues": []caddyconfig.Issue{},
				}
				if res.Skipped {
					payload["skipped"] = true
				} else {
					payload["skipped"] = false
				}
				_ = json.NewEncoder(cmd.OutOrStdout()).Encode(payload)
			default:
				switch {
				case res.Skipped:
					fmt.Fprintln(cmd.OutOrStdout(), "configuration is valid; build skipped (unchanged)")
				case res.Built:
					fmt.Fprintln(cmd.OutOrStdout(), "configuration is valid; Caddyfile tree published")
				default:
					fmt.Fprintln(cmd.OutOrStdout(), "configuration is valid")
				}
			}
			return nil
		},
	}
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.Flags().StringVarP(&configPath, "config", "c", "config/kcaddy.yaml", "path to redirector kcaddy.yaml (operator-trusted)")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text|json")
	cmd.Flags().BoolVar(&force, "force", false, "rebuild even when .kcaddy_state matches")
	return cmd
}

// AsExitCode maps an error to a process exit code (0/1/2).
func AsExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ec *ExitError
	if errors.As(err, &ec) {
		return ec.Code
	}
	return 2
}
