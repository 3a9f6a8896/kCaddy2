package ui

type ThemeTokens struct {
	CLISection     string
	CLICommand     string
	CLIDescription string
	CLIFlagName    string
	CLIFlagValue   string
	CLIExample     string
	TableHeader    string
	TableLine      string
	Info           string
	Success        string
	Warning        string
	Error          string
	Dim            string
	Accent         string
}

var theme = defaultTheme()

func defaultTheme() ThemeTokens {
	return ThemeTokens{
		CLISection:     "#FF4D6D",
		CLICommand:     "#7B68EE",
		CLIDescription: "#C7D0E0",
		CLIFlagName:    "#9AA4B2",
		CLIFlagValue:   "#F6C177",
		CLIExample:     "#5EEAD4",
		TableHeader:    "#F43F5E",
		TableLine:      "#6B7280",
		Info:           "#039BE5",
		Success:        "#00C853",
		Warning:        "#FFB300",
		Error:          "#FF1744",
		Dim:            "#6B7280",
		Accent:         "#5EEAD4",
	}
}

func SetTheme(tokens ThemeTokens) {
	theme = defaultTheme()
	if tokens.CLISection != "" {
		theme.CLISection = tokens.CLISection
	}
	if tokens.CLICommand != "" {
		theme.CLICommand = tokens.CLICommand
	}
	if tokens.CLIDescription != "" {
		theme.CLIDescription = tokens.CLIDescription
	}
	if tokens.CLIFlagName != "" {
		theme.CLIFlagName = tokens.CLIFlagName
	}
	if tokens.CLIFlagValue != "" {
		theme.CLIFlagValue = tokens.CLIFlagValue
	}
	if tokens.CLIExample != "" {
		theme.CLIExample = tokens.CLIExample
	}
	if tokens.TableHeader != "" {
		theme.TableHeader = tokens.TableHeader
	}
	if tokens.TableLine != "" {
		theme.TableLine = tokens.TableLine
	}
	if tokens.Info != "" {
		theme.Info = tokens.Info
	}
	if tokens.Success != "" {
		theme.Success = tokens.Success
	}
	if tokens.Warning != "" {
		theme.Warning = tokens.Warning
	}
	if tokens.Error != "" {
		theme.Error = tokens.Error
	}
	if tokens.Dim != "" {
		theme.Dim = tokens.Dim
	}
	if tokens.Accent != "" {
		theme.Accent = tokens.Accent
	}
}

func StyleCLISection(text string) string {
	return colorizeHex(text, theme.CLISection, true)
}

func StyleCLICommand(text string) string {
	return colorizeHex(text, theme.CLICommand, true)
}

func StyleCLIDescription(text string) string {
	return colorizeHex(text, theme.CLIDescription, false)
}

func StyleCLIFlagName(text string) string {
	return colorizeHex(text, theme.CLIFlagName, false)
}

func StyleCLIFlagValue(text string) string {
	return colorizeHex(text, theme.CLIFlagValue, false)
}

func StyleCLIExample(text string) string {
	return colorizeHex(text, theme.CLIExample, false)
}

func StyleTableHeader(text string) string {
	return colorizeHex(text, theme.TableHeader, true)
}

func StyleTableLine(text string) string {
	return colorizeHex(text, theme.TableLine, false)
}

func StyleInfo(text string) string {
	return colorizeHex(text, theme.Info, true)
}

func StyleSuccess(text string) string {
	return colorizeHex(text, theme.Success, true)
}

func StyleWarning(text string) string {
	return colorizeHex(text, theme.Warning, true)
}

func StyleError(text string) string {
	return colorizeHex(text, theme.Error, true)
}

func StyleDim(text string) string {
	return colorizeHex(text, theme.Dim, false)
}

func StyleAccent(text string) string {
	return colorizeHex(text, theme.Accent, false)
}
