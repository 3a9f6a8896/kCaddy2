package kcaddycli

import (
	"fmt"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/cli/ui"
	"github.com/spf13/cobra"
)

// Version is the kcaddy binary version (override with -ldflags "-X ...Version=").
var Version = "0.1.0"

// Commit and Date are stamped via -ldflags "-X .../kcaddycli.Commit=" / ".Date=".
var (
	Commit = "none"
	Date   = "unknown"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "version",
		Short:   "Print version",
		GroupID: ui.GroupComplementary,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s%s %s\n",
				ui.StyleCLICommand("kcaddy"),
				ui.StyleDim("v"),
				ui.StyleCLIFlagValue(Version),
				ui.StyleDim("(commit "+Commit+", built "+Date+")"),
			)
			return err
		},
	}
}

func newCompletionCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "completion [bash|zsh|fish|powershell]",
		Short:   "Generate the autocompletion script for the specified shell",
		GroupID: ui.GroupComplementary,
		Long: `Generate a shell completion script for kcaddy.

Install into your shell profile, or run "task completion:install" to install automatically.`,
		DisableFlagsInUseLine: true,
		ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
		Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch args[0] {
			case "bash":
				return cmd.Root().GenBashCompletion(cmd.OutOrStdout())
			case "zsh":
				return cmd.Root().GenZshCompletion(cmd.OutOrStdout())
			case "fish":
				return cmd.Root().GenFishCompletion(cmd.OutOrStdout(), true)
			case "powershell":
				return cmd.Root().GenPowerShellCompletionWithDesc(cmd.OutOrStdout())
			default:
				return fmt.Errorf("unsupported shell %q", args[0])
			}
		},
	}
}
