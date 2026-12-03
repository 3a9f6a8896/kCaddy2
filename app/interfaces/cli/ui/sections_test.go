package ui

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m")

func sectionedRoot() *cobra.Command {
	root := &cobra.Command{Use: "kcaddy", Short: "root"}
	root.PersistentFlags().String("server", "", "remote server URL")
	root.AddGroup(&cobra.Group{ID: GroupComplementary, Title: "Complementary"})

	mgt := &cobra.Command{Use: "mgt", Short: "Management server"}
	mgt.AddCommand(&cobra.Command{Use: "serve", Short: "Serve it", Run: func(*cobra.Command, []string) {}})
	root.AddCommand(mgt)
	root.AddCommand(&cobra.Command{Use: "status", Short: "Show status", Run: func(*cobra.Command, []string) {}})
	root.AddCommand(&cobra.Command{
		Use: "version", Short: "Print version", GroupID: GroupComplementary,
		Run: func(*cobra.Command, []string) {},
	})
	return root
}

func render(t *testing.T, cmd *cobra.Command) string {
	t.Helper()
	var out bytes.Buffer
	WriteHelp(cmd, &out)
	return out.String()
}

func TestWriteHelp_rootSections(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	out := render(t, sectionedRoot())

	for _, want := range []string{"Subcommands", "General flags", "Complementary", "redirection forge", "╭", "│", "╰"} {
		assert.Contains(t, out, want)
	}
	assert.Less(t, strings.Index(out, "Subcommands"), strings.Index(out, "General flags"))
	assert.Less(t, strings.Index(out, "General flags"), strings.Index(out, "Complementary"))

	sub := out[strings.Index(out, "Subcommands"):strings.Index(out, "General flags")]
	assert.Contains(t, sub, "mgt")
	assert.Contains(t, sub, "serve", "group children are listed under their group")
	assert.Contains(t, sub, "status")
	assert.NotContains(t, sub, "version", "complementary commands stay out of Subcommands")

	comp := out[strings.Index(out, "Complementary"):]
	assert.Contains(t, comp, "version")
	assert.NotContains(t, out, "\x1b[", "no color on a non-TTY")
}

func TestWriteHelp_bannerHasProductName(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("no-color", true)
	out := render(t, sectionedRoot())
	assert.Contains(t, out, "██")
	assert.Contains(t, out, "redirection forge")
}

func TestWriteHelp_forceColorEmitsANSI(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("force-color", true)
	out := render(t, sectionedRoot())
	assert.Contains(t, out, "\x1b[")
	assert.Contains(t, ansiRE.ReplaceAllString(out, ""), "KCADDY2", "slogan/banner survive stripping")
}

func TestWriteHelp_noColorHasNoANSI(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("force-color", true)
	viper.Set("no-color", true)
	out := render(t, sectionedRoot())
	assert.NotContains(t, out, "\x1b[")
	assert.Contains(t, out, "╭")
}

func TestWriteHelp_plainIsASCII(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("plain", true)
	viper.Set("force-color", true)
	out := render(t, sectionedRoot())
	assert.NotContains(t, out, "\x1b[")
	for _, r := range out {
		require.Less(t, int(r), 128, "plain output must be ASCII, got %q", r)
	}
	assert.Contains(t, out, "Subcommands")
	assert.Contains(t, out, "redirection forge")
}

func TestWriteHelp_panelsAreAligned(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	out := render(t, sectionedRoot())
	var widths []int
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "│") || strings.HasPrefix(line, "╰") {
			widths = append(widths, len([]rune(line)))
		}
	}
	require.NotEmpty(t, widths)
	for _, w := range widths {
		assert.Equal(t, widths[0], w, "all panel lines in a render share a width")
	}
}

func TestWriteHelp_subcommandShowsLocalAndGeneralFlags(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	root := sectionedRoot()
	status, _, err := root.Find([]string{"status"})
	require.NoError(t, err)
	status.Flags().String("format", "text", "output format")
	out := render(t, status)
	assert.NotContains(t, out, "██", "banner is root-only")
	assert.Contains(t, out, "Flags")
	assert.Contains(t, out, "--format")
	assert.Contains(t, out, "General flags")
	assert.Contains(t, out, "--server")
}
