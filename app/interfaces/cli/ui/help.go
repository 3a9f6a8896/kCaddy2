package ui

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// GroupComplementary is the Cobra group ID for completion/version/help.
const GroupComplementary = "complementary"

func availableChildren(cmd *cobra.Command) []*cobra.Command {
	var out []*cobra.Command
	for _, child := range cmd.Commands() {
		if !child.IsAvailableCommand() || child.IsAdditionalHelpTopicCommand() {
			continue
		}
		out = append(out, child)
	}
	return out
}

// subcommandRows lists non-complementary children; at the root, group
// commands also list their own children as a tree.
func subcommandRows(cmd *cobra.Command) []panelRow {
	bx := boxFor()
	var rows []panelRow
	for _, child := range availableChildren(cmd) {
		if child.GroupID == GroupComplementary {
			continue
		}
		rows = append(rows, panelRow{Label: child.Name(), Text: child.Short})
		if cmd.HasParent() {
			continue
		}
		kids := availableChildren(child)
		for i, k := range kids {
			glyph := bx.mid
			if i == len(kids)-1 {
				glyph = bx.last
			}
			rows = append(rows, panelRow{Prefix: " " + glyph + " ", Label: k.Name(), Text: k.Short, LabelStyle: StyleCLIFlagName})
		}
	}
	return rows
}

func complementaryRows(cmd *cobra.Command) []panelRow {
	var rows []panelRow
	for _, child := range availableChildren(cmd) {
		if child.GroupID == GroupComplementary {
			rows = append(rows, panelRow{Label: child.Name(), Text: child.Short})
		}
	}
	// Cobra's built-in help command is hidden from IsAvailableCommand; surface it at the root.
	if !cmd.HasParent() && len(rows) > 0 {
		rows = append(rows, panelRow{Label: "help", Text: "Help about any command"})
	}
	return rows
}

// WriteHelp renders a sectioned help page for cmd: banner (root only),
// Subcommands, Flags / General flags, and Complementary panels.
func WriteHelp(cmd *cobra.Command, w io.Writer) {
	if !cmd.HasParent() {
		fmt.Fprint(w, Banner())
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, StyleCLISection("Usage:"))
	fmt.Fprintf(w, "  %s\n\n", StyleCLICommand(strings.TrimSpace(cmd.UseLine())))

	if cmd.Long != "" {
		fmt.Fprintf(w, "%s\n\n", StyleCLIDescription(strings.TrimSpace(cmd.Long)))
	} else if cmd.Short != "" {
		fmt.Fprintf(w, "%s\n\n", StyleCLIDescription(strings.TrimSpace(cmd.Short)))
	}

	type panel struct {
		title string
		rows  []panelRow
	}
	panels := []panel{{"Subcommands", subcommandRows(cmd)}}
	if cmd.HasParent() {
		panels = append(panels,
			panel{"Flags", flagRows(cmd.LocalFlags())},
			panel{"General flags", flagRows(cmd.InheritedFlags())})
	} else {
		panels = append(panels, panel{"General flags", flagRows(cmd.LocalFlags())})
	}
	panels = append(panels, panel{"Complementary", complementaryRows(cmd)})

	width := 0
	for _, p := range panels {
		if len(p.rows) > 0 {
			if n := panelWidth(p.title, p.rows); n > width {
				width = n
			}
		}
	}
	for _, p := range panels {
		if len(p.rows) == 0 {
			continue
		}
		writePanel(w, p.title, p.rows, width)
		fmt.Fprintln(w)
	}

	if cmd.HasExample() {
		fmt.Fprintln(w, StyleCLISection("Examples:"))
		for _, line := range strings.Split(strings.TrimSpace(cmd.Example), "\n") {
			fmt.Fprintf(w, "  %s\n", StyleCLIExample(line))
		}
		fmt.Fprintln(w)
	}
}

func flagRows(set *pflag.FlagSet) []panelRow {
	var rows []panelRow
	set.VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden {
			return
		}
		name := "--" + flag.Name
		if flag.Shorthand != "" && flag.ShorthandDeprecated == "" {
			name = fmt.Sprintf("-%s, --%s", flag.Shorthand, flag.Name)
		}
		text := flag.Usage
		if flag.DefValue != "" && flag.DefValue != "false" {
			text += fmt.Sprintf(" (default %q)", flag.DefValue)
		}
		rows = append(rows, panelRow{Label: name, Text: text, LabelStyle: StyleCLIFlagName})
	})
	return rows
}

// HelpFunc returns a Cobra help handler that renders colorized output.
func HelpFunc() func(*cobra.Command, []string) {
	return func(cmd *cobra.Command, _ []string) {
		WriteHelp(cmd, cmd.OutOrStdout())
	}
}
