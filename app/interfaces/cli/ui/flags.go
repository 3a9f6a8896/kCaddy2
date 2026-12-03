package ui

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// BindGlobalFlags installs the shared presentation flags (--no-color,
// --force-color, --plain) on root, binds them to viper (read by
// ColorsEnabled/IsPlain), and installs the sectioned help renderer.
func BindGlobalFlags(root *cobra.Command) {
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		WriteHelp(cmd, cmd.OutOrStdout())
	})

	viper.SetDefault("no-color", false)
	viper.SetDefault("force-color", false)
	viper.SetDefault("plain", false)

	root.PersistentFlags().Bool("no-color", false, "disable ANSI colors")
	root.PersistentFlags().Bool("force-color", false, "force ANSI colors even when not a TTY")
	root.PersistentFlags().Bool("plain", false, "plain output (ASCII, no color, no spinner)")

	_ = viper.BindPFlag("no-color", root.PersistentFlags().Lookup("no-color"))
	_ = viper.BindPFlag("force-color", root.PersistentFlags().Lookup("force-color"))
	_ = viper.BindPFlag("plain", root.PersistentFlags().Lookup("plain"))
}
