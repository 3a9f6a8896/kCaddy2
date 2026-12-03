package ui

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	ansiReset = "\x1b[0m"
)

func colorize(text, code string) string {
	if !ColorsEnabled() {
		return text
	}
	return fmt.Sprintf("%s%s%s", code, text, ansiReset)
}

func colorizeHex(text, hex string, bold bool) string {
	code := ansiFromHex(hex, bold)
	if code == "" {
		return text
	}
	return colorize(text, code)
}

func ansiFromHex(hex string, bold bool) string {
	trimmed := strings.TrimSpace(hex)
	if len(trimmed) != 7 || !strings.HasPrefix(trimmed, "#") {
		return ""
	}
	r, err := strconv.ParseUint(trimmed[1:3], 16, 8)
	if err != nil {
		return ""
	}
	g, err := strconv.ParseUint(trimmed[3:5], 16, 8)
	if err != nil {
		return ""
	}
	b, err := strconv.ParseUint(trimmed[5:7], 16, 8)
	if err != nil {
		return ""
	}
	if bold {
		return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm", r, g, b)
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}
