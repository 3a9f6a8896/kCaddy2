package ui

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// panelRow is one line inside a section panel: [Prefix]Label  Text.
type panelRow struct {
	Prefix     string // tree glyph, rendered dim
	Label      string
	Text       string
	LabelStyle func(string) string
}

type boxChars struct {
	tl, tr, bl, br, h, v string
	mid, last            string
}

func boxFor() boxChars {
	if IsPlain() {
		return boxChars{tl: "+", tr: "+", bl: "+", br: "+", h: "-", v: "|", mid: "|-", last: "`-"}
	}
	return boxChars{tl: "╭", tr: "╮", bl: "╰", br: "╯", h: "─", v: "│", mid: "├─", last: "╰─"}
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// panelWidth returns the inner width a panel needs, computed on uncolored text.
func panelWidth(title string, rows []panelRow) int {
	labelW := 0
	for _, r := range rows {
		if n := runeLen(r.Prefix) + runeLen(r.Label); n > labelW {
			labelW = n
		}
	}
	inner := runeLen(title) + 4
	for _, r := range rows {
		n := 1 + labelW
		if r.Text != "" {
			n += 2 + runeLen(r.Text)
		}
		n++ // trailing pad
		if n > inner {
			inner = n
		}
	}
	return inner
}

// writePanel renders a titled box at least minInner wide. All widths are
// computed on uncolored text so ANSI codes never skew alignment.
func writePanel(w io.Writer, title string, rows []panelRow, minInner int) {
	if len(rows) == 0 {
		return
	}
	bx := boxFor()

	labelW := 0
	for _, r := range rows {
		if n := runeLen(r.Prefix) + runeLen(r.Label); n > labelW {
			labelW = n
		}
	}
	inner := panelWidth(title, rows)
	if minInner > inner {
		inner = minInner
	}

	top := StyleTableLine(bx.tl+bx.h) + " " + StyleCLISection(title) + " " +
		StyleTableLine(strings.Repeat(bx.h, inner-runeLen(title)-3)+bx.tr)
	fmt.Fprintln(w, top)

	for _, r := range rows {
		style := r.LabelStyle
		if style == nil {
			style = StyleCLICommand
		}
		var used int
		line := " " + StyleDim(r.Prefix) + style(r.Label)
		if r.Text != "" {
			pad := labelW - runeLen(r.Prefix) - runeLen(r.Label)
			line += strings.Repeat(" ", pad+2) + StyleCLIDescription(r.Text)
			used = 1 + labelW + 2 + runeLen(r.Text)
		} else {
			used = 1 + runeLen(r.Prefix) + runeLen(r.Label)
		}
		line += strings.Repeat(" ", inner-used)
		fmt.Fprintln(w, StyleTableLine(bx.v)+line+StyleTableLine(bx.v))
	}
	fmt.Fprintln(w, StyleTableLine(bx.bl+strings.Repeat(bx.h, inner)+bx.br))
}
