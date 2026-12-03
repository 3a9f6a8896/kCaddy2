package clientcli

import "github.com/spf13/cobra"

// NewRootCmd builds a bare root with the client commands registered, for tests.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{Use: "kcaddy"}
	Register(root)
	return root
}
