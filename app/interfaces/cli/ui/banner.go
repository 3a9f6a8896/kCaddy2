package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Slogan is the product tagline shown under the banner.
const Slogan = "redirection forge"

// ProductName is the banner wordmark.
const ProductName = "KCADDY2"

var bannerGlyphs = [][]string{
	{ // K
		"██╗  ██╗",
		"██║ ██╔╝",
		"█████╔╝ ",
		"██╔═██╗ ",
		"██║  ██╗",
		"╚═╝  ╚═╝",
	},
	{ // C
		" ██████╗",
		"██╔════╝",
		"██║     ",
		"██║     ",
		"╚██████╗",
		" ╚═════╝",
	},
	{ // A
		" █████╗ ",
		"██╔══██╗",
		"███████║",
		"██╔══██║",
		"██║  ██║",
		"╚═╝  ╚═╝",
	},
	{ // D
		"██████╗ ",
		"██╔══██╗",
		"██║  ██║",
		"██║  ██║",
		"██████╔╝",
		"╚═════╝ ",
	},
	{ // D
		"██████╗ ",
		"██╔══██╗",
		"██║  ██║",
		"██║  ██║",
		"██████╔╝",
		"╚═════╝ ",
	},
	{ // Y
		"██╗   ██╗",
		"╚██╗ ██╔╝",
		" ╚████╔╝ ",
		"  ╚██╔╝  ",
		"   ██║   ",
		"   ╚═╝   ",
	},
	{ // 2
		"██████╗ ",
		"╚════██╗",
		" █████╔╝",
		"██╔═══╝ ",
		"███████╗",
		"╚══════╝",
	},
}

// bannerLines returns the uncolored banner art rows.
func bannerLines() []string {
	rows := len(bannerGlyphs[0])
	lines := make([]string, rows)
	for r := 0; r < rows; r++ {
		var b strings.Builder
		for i, g := range bannerGlyphs {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(g[r])
		}
		lines[r] = b.String()
	}
	return lines
}

// Banner renders the KCADDY2 banner and slogan. Plain mode emits a single
// ASCII line; no-color mode emits the art without escape codes; color mode
// applies a left-to-right gradient.
func Banner() string {
	if IsPlain() {
		return fmt.Sprintf("%s - %s\n", ProductName, Slogan)
	}
	lines := bannerLines()
	width := 0
	for _, l := range lines {
		if n := utf8.RuneCountInString(l); n > width {
			width = n
		}
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(gradient(l, width))
		b.WriteString("\n")
	}
	b.WriteString("  " + StyleCLISection(ProductName) + StyleDim(" ── ") + StyleAccent(Slogan) + StyleDim(" ──") + "\n")
	return b.String()
}

// gradient colors each rune of s from the command accent to the accent color
// across width columns. Returns s unchanged when colors are disabled.
func gradient(s string, width int) string {
	if !ColorsEnabled() {
		return s
	}
	from := hexRGB(theme.CLICommand)
	to := hexRGB(theme.Accent)
	var b strings.Builder
	x := 0
	for _, r := range s {
		if r == ' ' {
			b.WriteRune(r)
			x++
			continue
		}
		t := 0.0
		if width > 1 {
			t = float64(x) / float64(width-1)
		}
		c := [3]int{}
		for i := range c {
			c[i] = from[i] + int(float64(to[i]-from[i])*t)
		}
		fmt.Fprintf(&b, "\x1b[1;38;2;%d;%d;%dm%c%s", c[0], c[1], c[2], r, ansiReset)
		x++
	}
	return b.String()
}

func hexRGB(hex string) [3]int {
	var r, g, bl int
	if _, err := fmt.Sscanf(strings.TrimSpace(hex), "#%02x%02x%02x", &r, &g, &bl); err != nil {
		return [3]int{255, 255, 255}
	}
	return [3]int{r, g, bl}
}
