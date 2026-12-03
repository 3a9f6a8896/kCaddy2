package startercli

import (
	"fmt"
	"text/tabwriter"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/spf13/cobra"
)

// generatedAt is the version-frozen date stamped into the release manifest.
const generatedAt = "2026-12-01"

func newListCmd() *cobra.Command {
	var asJSON bool
	var stamp string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the built-in starters",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if asJSON {
				raw, err := scenariostore.ManifestJSON(stamp)
				if err != nil {
					return err
				}
				_, err = cmd.OutOrStdout().Write(raw)
				return err
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tNAME\tDESCRIPTION")
			for _, m := range scenariostore.StarterMeta() {
				fmt.Fprintf(tw, "%s\t%s\t%s\n", m.ID, m.Name, m.Description)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit manifest JSON (same bytes as release artifact)")
	cmd.Flags().StringVar(&stamp, "generated-at", generatedAt, "generated_at stamp for --json (release passes the commit date)")
	return cmd
}
