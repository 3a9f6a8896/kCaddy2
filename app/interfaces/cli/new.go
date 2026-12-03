package cli

import (
	"fmt"
	"os"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/cli/ui"
	"github.com/3a9f6a8896/kcaddy2/app/services/scaffold"
	"github.com/spf13/cobra"
)

func newNewCmd() *cobra.Command {
	var (
		edition    string
		outDir     string
		modulePath string
		apply      bool
		standalone bool
	)

	cmd := &cobra.Command{
		Use:   "new",
		Short: "Scaffold a new edition-specific project copy",
		Long: `Creates a new project by copying the current source tree and pruning modules
that are not part of the chosen edition. Dry-run by default — pass --apply to write files.

Flags --edition and --standalone are orthogonal:
  --edition     Prunes modules not enabled for that edition (public, standard, enterprise).
  --standalone  Strips the AI-OS / project meta-layer (ai-os/, project/); writes minimal
                README/AGENTS stubs for pattern inheritance. Not production-ready —
                security source of truth is stripped. Can be combined with --edition.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if outDir == "" {
				return fmt.Errorf("--out is required")
			}
			srcDir, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("get working dir: %w", err)
			}

			cfg := scaffold.Config{
				SrcDir:     srcDir,
				OutDir:     outDir,
				Edition:    edition,
				ModulePath: modulePath,
				Apply:      apply,
				Standalone: standalone,
			}

			plan, err := scaffold.Apply(cfg, nil)
			if err != nil {
				return err
			}

			copied, excluded, overridden := 0, 0, 0
			for _, e := range plan {
				switch e.Action {
				case scaffold.ActionCopy:
					copied++
				case scaffold.ActionExclude, scaffold.ActionDeny:
					excluded++
				case scaffold.ActionOverride:
					overridden++
				}
			}

			if !apply {
				ui.PrintInfo(cmd.ErrOrStderr(),
					"dry-run: would copy %d files, exclude %d, override %d (use --apply to write)",
					copied, excluded, overridden,
				)
			} else if standalone {
				ui.PrintInfo(cmd.ErrOrStderr(),
					"scaffolded standalone (%s edition) to %s: %d copied, %d excluded, %d overridden (not production-ready; security SoT stripped)",
					edition, outDir, copied, excluded, overridden,
				)
			} else {
				ui.PrintInfo(cmd.ErrOrStderr(),
					"scaffolded %s edition to %s: %d copied, %d excluded, %d overridden",
					edition, outDir, copied, excluded, overridden,
				)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&edition, "edition", "standard", "target edition (public, standard, enterprise); orthogonal to --standalone")
	cmd.Flags().BoolVar(&standalone, "standalone", false, "strip ai-os/ and project/ meta-layer; write minimal README/AGENTS stubs (orthogonal to --edition; not production-ready)")
	cmd.Flags().StringVar(&outDir, "out", "", "output directory (required, must be empty)")
	cmd.Flags().StringVar(&modulePath, "module", "", "new Go module path (default: keep source path)")
	cmd.Flags().BoolVar(&apply, "apply", false, "write files (default: dry-run only)")

	return cmd
}
