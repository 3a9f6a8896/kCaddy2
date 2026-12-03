// Package cli is the `kcaddy mgt` command group (management server, db, scaffold).
// It is a leaf builder: it must not import kcaddycli (depguard).
package cli

import (
	"github.com/3a9f6a8896/kcaddy2/app/services/framework"
	"github.com/spf13/cobra"
)

// RegisterMgt adds the `mgt` group (serve, db, new, healthcheck) onto root,
// gated by the framework manifest. `--config` is scoped to the group because
// the mgt framework config and the redirector kcaddy.yaml are different files.
func RegisterMgt(root *cobra.Command) error {
	manifest, err := framework.Load()
	if err != nil {
		return err
	}

	mgt := &cobra.Command{
		Use:   "mgt",
		Short: "Management server: serve, db, new, healthcheck",
		Long:  "Management server: Postgres, River, agent WebSocket accept, embedded Console UI.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	var configPath string
	mgt.PersistentFlags().StringVar(&configPath, "config", "", "path to the management framework kcaddy.yaml")

	if manifest.ModuleEnabled("serve") {
		mgt.AddCommand(newServeCmd(&configPath))
	}
	mgt.AddCommand(newDBCmd(&configPath))
	if manifest.ModuleEnabled("new") {
		mgt.AddCommand(newNewCmd())
	}
	if manifest.ModuleEnabled("healthcheck") {
		mgt.AddCommand(newHealthcheckCmd(&configPath))
	}

	root.AddCommand(mgt)
	return nil
}
