// Package kcaddycli assembles the single `kcaddy` binary from the leaf command
// builders (cli.RegisterMgt, agentcli.NewRunCmd, caddydcli.NewRunCmd,
// clientcli.Register, compilercli.Register). Leaves must never import this
// package (depguard); isolation between leaves is enforced per package.
package kcaddycli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/agentcli"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/caddydcli"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/cli"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/cli/ui"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/clientcli"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/compilercli"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/startercli"
	"github.com/spf13/cobra"
)

// topLevelOrder is the display order of the root command (plan layout table).
var topLevelOrder = []string{"mgt", "agent", "caddy", "auth", "status", "validate", "build", "schema", "mgmt", "starter"}

// NewRootCmd builds the full `kcaddy` command tree.
func NewRootCmd() (*cobra.Command, error) {
	cobra.EnableCommandSorting = false

	root := &cobra.Command{
		Use:   "kcaddy",
		Short: "kCaddy2 — redirection forge",
		Long: "kCaddy2 is one binary for the management server (mgt), the local agent (agent), " +
			"the Caddy daemon and its control (caddy), and the redirector compiler (validate, build, schema).",
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddGroup(&cobra.Group{ID: ui.GroupComplementary, Title: "Complementary"})
	root.SetHelpCommandGroupID(ui.GroupComplementary)
	ui.BindGlobalFlags(root)

	if err := cli.RegisterMgt(root); err != nil {
		return nil, err
	}

	agent := &cobra.Command{
		Use:   "agent",
		Short: "Local agent daemon: run",
		Long:  "Standalone agent daemon: local SQLite state, UDS control on agent.sock, outbound management WebSocket.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	agent.AddCommand(agentcli.NewRunCmd())
	root.AddCommand(agent)

	clientcli.Register(root) // auth, status, caddy group + --server
	caddy, _, err := root.Find([]string{"caddy"})
	if err != nil || caddy == root {
		return nil, fmt.Errorf("kcaddycli: clientcli did not register the caddy group")
	}
	caddy.AddCommand(caddydcli.NewRunCmd())

	compilercli.Register(root) // validate, schema, mgmt, build
	startercli.Register(root)  // starter list/apply

	root.AddCommand(newCompletionCmd(), newVersionCmd())
	reorder(root)
	root.InitDefaultHelpCmd()
	return root, nil
}

func reorder(root *cobra.Command) {
	byName := map[string]*cobra.Command{}
	for _, c := range root.Commands() {
		byName[c.Name()] = c
	}
	root.RemoveCommand(root.Commands()...)
	for _, name := range topLevelOrder {
		if c, ok := byName[name]; ok {
			root.AddCommand(c)
			delete(byName, name)
		}
	}
	for _, name := range []string{"completion", "version"} {
		if c, ok := byName[name]; ok {
			root.AddCommand(c)
			delete(byName, name)
		}
	}
	for _, c := range byName { // anything unexpected still shows up
		root.AddCommand(c)
	}
}

// Run executes the kcaddy CLI and returns the process exit code:
// 0 success, 1 validation failure, 2 usage / I/O / stub (compilercli.ExitError).
func Run(args []string, stdout, stderr io.Writer) int {
	if err := config.InitHome(func(m string) { fmt.Fprintln(stderr, "warning: "+m) }); err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	root, err := NewRootCmd()
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.ExecuteContext(context.Background()); err != nil {
		return report(err, stderr)
	}
	return 0
}

// report ports kcaddyctl's exit-code mapping and stderr policy.
func report(err error, stderr io.Writer) int {
	code := compilercli.AsExitCode(err)
	var ec *compilercli.ExitError
	isExit := errors.As(err, &ec)
	switch {
	case isExit && ec.Msg != "":
		fmt.Fprintln(stderr, ec.Msg)
	case code == 2 && !isExit:
		fmt.Fprintln(stderr, err.Error())
	case code == 2 && isExit && ec.Msg == "":
		// mgmt stub: message already on stdout
	case code != 1:
		fmt.Fprintln(stderr, err.Error())
	}
	return code
}
