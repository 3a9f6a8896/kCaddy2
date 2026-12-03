// Package clientcli is the remote/local CLI client command set for kCaddy2
// (auth, status, caddy group). It may only import app/contract, net/http,
// platform clients, and credential-store packages — never app/core,
// app/services/*, app/interfaces/http, or kcaddycli.
package clientcli

import (
	"github.com/spf13/cobra"
)

// Register adds auth, status, and the `caddy` control group onto root and
// owns the root-level --server flag.
//
// Default transport is the local Unix domain control socket under
// $XDG_RUNTIME_DIR/kcaddy (no TCP, no network); passing --server switches to
// the remote management HTTP client-auth path instead.
func Register(root *cobra.Command) {
	var server string
	root.PersistentFlags().StringVar(&server, "server", "",
		"management API server URL (default: local agent over Unix domain socket)")

	root.AddCommand(newAuthCmd(&server))
	root.AddCommand(newStatusCmd(&server))
	root.AddCommand(newCaddyCmd())
}
