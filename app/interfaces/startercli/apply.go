package startercli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/spf13/cobra"
)

// applyMaxDomainLines caps --domain-from-file to protect the CLI against a
// pathological input: 10_000 lines and 1 MiB.
const (
	applyMaxDomainLines = 10_000
	applyMaxDomainBytes = 1 << 20
)

func newApplyCmd() *cobra.Command {
	var (
		varFlags    []string
		varFile     string
		domainFile  string
		outputPath  string
		forceOutput bool
	)
	cmd := &cobra.Command{
		Use:   "apply <starter-id>",
		Short: "Render a bundled starter with user-bound variables",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			schema, err := scenariostore.SchemaFor(id)
			if err != nil {
				return err
			}
			vars := map[string]any{}
			if varFile != "" {
				if err := loadVarFile(varFile, vars); err != nil {
					return err
				}
			}
			domainListKeys := map[string]bool{}
			for _, f := range schema.Fields {
				if f.Type == "domain-list" {
					domainListKeys[f.ID] = true
				}
			}
			if err := applyVarFlags(varFlags, domainListKeys, vars); err != nil {
				return err
			}
			if domainFile != "" {
				domainKey, err := pickDomainKey(schema)
				if err != nil {
					return err
				}
				list, err := readDomainFile(domainFile)
				if err != nil {
					return err
				}
				if existing, ok := vars[domainKey].([]string); ok {
					vars[domainKey] = append(existing, list...)
				} else {
					vars[domainKey] = list
				}
			}
			res, err := scenariostore.Render(id, vars)
			if err != nil {
				var re *scenariostore.RenderError
				if errors.As(err, &re) && len(re.Fields) > 0 {
					for _, fe := range re.Fields {
						fmt.Fprintf(cmd.ErrOrStderr(), "error: %s: %s [%s]\n", fe.Field, fe.Message, fe.Code)
					}
					return fmt.Errorf("render failed")
				}
				return err
			}
			return writeOutput(cmd, outputPath, forceOutput, res.YAML)
		},
	}
	cmd.Flags().StringArrayVar(&varFlags, "var", nil, "variable binding key=value (repeatable)")
	cmd.Flags().StringVar(&varFile, "var-file", "", "KEY=VALUE var file (one per line, # for comments)")
	cmd.Flags().StringVar(&domainFile, "domain-from-file", "", "newline-delimited domain list; appended to the schema's domain-list field")
	cmd.Flags().StringVar(&outputPath, "output", "-", "output path; '-' for stdout, refuses symlink targets")
	cmd.Flags().BoolVar(&forceOutput, "force", false, "overwrite --output file if it exists (never for symlinks)")
	return cmd
}

// applyVarFlags parses --var flags. Duplicates for the same key error out
// unless the key is a domain-list (repeatables accumulate as a []string).
func applyVarFlags(flags []string, domainListKeys map[string]bool, vars map[string]any) error {
	for _, raw := range flags {
		k, v, ok := strings.Cut(raw, "=")
		if !ok {
			return fmt.Errorf("invalid --var %q (expected key=value)", raw)
		}
		k = strings.TrimSpace(k)
		if k == "" {
			return fmt.Errorf("invalid --var %q (empty key)", raw)
		}
		if _, dup := vars[k]; dup && !domainListKeys[k] {
			return fmt.Errorf("duplicate --var %q (field is not a domain-list)", k)
		}
		if domainListKeys[k] {
			existing, _ := vars[k].([]string)
			vars[k] = append(existing, v)
			continue
		}
		vars[k] = v
	}
	return nil
}

// loadVarFile reads KEY=VALUE lines into vars. '#' starts a comment.
func loadVarFile(path string, vars map[string]any) error {
	f, err := os.Open(path) //nolint:gosec // user-supplied path is intentional
	if err != nil {
		return fmt.Errorf("open --var-file: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("--var-file %s: malformed line %q", path, line)
		}
		vars[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read --var-file: %w", err)
	}
	return nil
}

// pickDomainKey returns the first domain-list field id in the schema.
func pickDomainKey(schema scenariostore.Schema) (string, error) {
	for _, f := range schema.Fields {
		if f.Type == "domain-list" {
			return f.ID, nil
		}
	}
	return "", errors.New("--domain-from-file given but schema has no domain-list field")
}

// readDomainFile reads a UTF-8 newline-delimited domain list. BOM + CR are
// stripped, empty lines skipped, dedupe applied, size capped.
func readDomainFile(path string) ([]string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat --domain-from-file: %w", err)
	}
	if fi.Size() > applyMaxDomainBytes {
		return nil, fmt.Errorf("--domain-from-file %s: over %d bytes", path, applyMaxDomainBytes)
	}
	data, err := os.ReadFile(path) //nolint:gosec // user-supplied path
	if err != nil {
		return nil, fmt.Errorf("read --domain-from-file: %w", err)
	}
	// Strip UTF-8 BOM and CR.
	s := strings.TrimPrefix(string(data), "\ufeff")
	s = strings.ReplaceAll(s, "\r", "")
	lines := strings.Split(s, "\n")
	if len(lines) > applyMaxDomainLines {
		return nil, fmt.Errorf("--domain-from-file %s: over %d lines", path, applyMaxDomainLines)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	return out, nil
}

// writeOutput honours --output: '-' is stdout; a path is refused on symlink
// target; existing file requires --force; create with O_CREAT|O_EXCL at mode
// 0644.
func writeOutput(cmd *cobra.Command, path string, force bool, data []byte) error {
	if path == "-" {
		_, err := cmd.OutOrStdout().Write(data)
		return err
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to follow symlink: %s", path)
		}
		if !force {
			return fmt.Errorf("output %s exists (use --force to overwrite)", path)
		}
		return os.WriteFile(path, data, 0o644) //nolint:gosec // 0644 is intentional
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}
