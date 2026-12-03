package ui

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSemanticStyles(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("force-color", true)

	assert.Contains(t, StyleInfo("info"), "\x1b[")
	assert.Contains(t, StyleSuccess("ok"), "\x1b[")
	assert.Contains(t, StyleWarning("warn"), "\x1b[")
	assert.Contains(t, StyleError("err"), "\x1b[")
	assert.Contains(t, StyleAccent("accent"), "\x1b[")
}

func TestWriteHelp_colorizedSections(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("force-color", true)

	cmd := &cobra.Command{
		Use:   "demo",
		Short: "A demo command",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "sub",
		Short: "A subcommand",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	})

	var out bytes.Buffer
	WriteHelp(cmd, &out)
	rendered := out.String()

	assert.Contains(t, rendered, "Usage:")
	assert.Contains(t, rendered, "Subcommands")
	assert.Contains(t, rendered, "demo")
	assert.Contains(t, rendered, "\x1b[")
}

func TestPrintSuccess_plainMode(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("plain", true)

	var out bytes.Buffer
	PrintSuccess(&out, "done")
	require.Contains(t, out.String(), "done")
	assert.NotContains(t, out.String(), "\x1b[")
}
