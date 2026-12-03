// Package startercli ships the `kcaddy starter` command group: list the
// bundled starters and apply one with user-bound variables. It is a leaf
// package — it must not import kcaddycli.
package startercli

import "github.com/spf13/cobra"

// Register wires the `starter` parent and its `list` + `apply` subcommands
// onto root.
func Register(root *cobra.Command) {
	parent := &cobra.Command{
		Use:   "starter",
		Short: "List and render bundled starter kcaddy.yaml templates",
		Long:  "Browse the set of built-in starters, then render one by binding its variables.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	parent.AddCommand(newListCmd())
	parent.AddCommand(newApplyCmd())
	root.AddCommand(parent)
}
