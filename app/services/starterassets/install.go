package starterassets

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Install writes the bundled static assets under wwwDir/static-defaults.
// Current payload: 404.html.
//
// Create semantics: first write uses O_CREAT|O_EXCL at mode 0644. On a
// subsequent run, if the existing file has a different sha256 and force is
// false, Install skips it and appends a warning. If force is true, it
// overwrites with os.WriteFile at mode 0644. Matching checksums are no-ops.
//
// Returned []string is the warnings slice (never nil, empty when none).
func Install(wwwDir string, force bool) ([]string, error) {
	if wwwDir == "" {
		return nil, errors.New("starterassets: wwwDir is required")
	}
	outDir := filepath.Join(wwwDir, "static-defaults")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("starterassets: mkdir %s: %w", outDir, err)
	}
	warnings := []string{}
	target := filepath.Join(outDir, "404.html")
	wantSum := sha256.Sum256(Nginx404)
	existing, err := os.ReadFile(target) //nolint:gosec // target is under wwwDir composed above
	switch {
	case errors.Is(err, fs.ErrNotExist):
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return warnings, fmt.Errorf("starterassets: create %s: %w", target, err)
		}
		if _, err := f.Write(Nginx404); err != nil {
			_ = f.Close()
			return warnings, fmt.Errorf("starterassets: write %s: %w", target, err)
		}
		if err := f.Close(); err != nil {
			return warnings, fmt.Errorf("starterassets: close %s: %w", target, err)
		}
	case err != nil:
		return warnings, fmt.Errorf("starterassets: read %s: %w", target, err)
	default:
		gotSum := sha256.Sum256(existing)
		if gotSum == wantSum {
			break
		}
		if !force {
			warnings = append(warnings, fmt.Sprintf("skipped %s: existing file differs (use force to overwrite)", target))
			break
		}
		if err := os.WriteFile(target, Nginx404, 0o644); err != nil { //nolint:gosec // same reason
			return warnings, fmt.Errorf("starterassets: overwrite %s: %w", target, err)
		}
	}
	return warnings, nil
}
