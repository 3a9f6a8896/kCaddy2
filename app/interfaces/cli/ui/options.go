package ui

import (
	"os"
	"strings"

	"github.com/spf13/viper"
	"golang.org/x/term"
)

type OutputMode string

const (
	OutputJSON  OutputMode = "json"
	OutputTable OutputMode = "table"
	OutputText  OutputMode = "text"
)

func CurrentOutputMode() OutputMode {
	mode := strings.ToLower(strings.TrimSpace(viper.GetString("output")))
	switch OutputMode(mode) {
	case OutputTable, OutputText:
		return OutputMode(mode)
	default:
		return OutputJSON
	}
}

func IsPlain() bool {
	return viper.GetBool("plain")
}

func ColorsEnabled() bool {
	if IsPlain() || viper.GetBool("no-color") {
		return false
	}
	if viper.GetBool("force-color") {
		return true
	}
	return IsInteractiveTerminal()
}

func SpinnerEnabled() bool {
	if IsPlain() || viper.GetBool("no-spinner") {
		return false
	}
	return IsInteractiveTerminal()
}

func IsInteractiveTerminal() bool {
	if os.Getenv("CI") != "" {
		return false
	}
	return term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}
