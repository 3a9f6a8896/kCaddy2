package ui

import (
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestDefaultThemeTokens(t *testing.T) {
	tokens := defaultTheme()
	assert.Equal(t, "#FF4D6D", tokens.CLISection)
	assert.Equal(t, "#7B68EE", tokens.CLICommand)
	assert.Equal(t, "#039BE5", tokens.Info)
	assert.Equal(t, "#00C853", tokens.Success)
	assert.Equal(t, "#FFB300", tokens.Warning)
	assert.Equal(t, "#FF1744", tokens.Error)
	assert.Equal(t, "#6B7280", tokens.Dim)
	assert.Equal(t, "#5EEAD4", tokens.Accent)
}

func TestSetThemeOverride(t *testing.T) {
	SetTheme(ThemeTokens{CLISection: "#AABBCC"})
	rendered := StyleCLISection("Usage:")
	assert.Contains(t, rendered, "Usage:")
}

func TestStyleCLISection_ColorizedWhenEnabled(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("force-color", true)

	SetTheme(ThemeTokens{CLISection: "#FF0000"})
	rendered := StyleCLISection("Usage:")
	assert.Contains(t, rendered, "\x1b[")
	assert.Contains(t, rendered, "Usage:")
}

func TestAnsiFromHex_InvalidInputReturnsEmpty(t *testing.T) {
	assert.Equal(t, "", ansiFromHex("not-a-color", true))
	assert.Equal(t, "", ansiFromHex("#12", false))
}

func TestColorizeHex_ValidHex(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.Set("force-color", true)

	out := colorizeHex("ok", "#FF0000", false)
	assert.Contains(t, out, "ok")
	assert.Contains(t, out, "\x1b[")
}
