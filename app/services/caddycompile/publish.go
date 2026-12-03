package caddycompile

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// generatedArtifacts are the only paths swapped into OutputRoot.
var generatedArtifacts = []string{"Caddyfile", "helpers", "sites-enabled"}

// publishAtomic moves generated tree from tempDir into outputRoot using a
// sibling backup of prior artifacts. On failure, restores backup.
func publishAtomic(outputRoot, tempDir string) (err error) {
	if err := os.MkdirAll(outputRoot, 0o755); err != nil {
		return fmt.Errorf("caddycompile: mkdir output: %w", err)
	}
	// Backup inside outputRoot (same FS) — parent Dir(outputRoot) may be off-volume in Docker.
	backupRoot, err := os.MkdirTemp(outputRoot, ".kcaddy_bak_*")
	if err != nil {
		return fmt.Errorf("caddycompile: mkdir backup: %w", err)
	}
	defer func() {
		if err != nil {
			_ = restoreBackup(outputRoot, backupRoot)
		}
		_ = os.RemoveAll(backupRoot)
	}()

	// Move live artifacts aside (if present).
	for _, name := range generatedArtifacts {
		live := filepath.Join(outputRoot, name)
		if _, stErr := os.Lstat(live); stErr != nil {
			if os.IsNotExist(stErr) {
				continue
			}
			return fmt.Errorf("caddycompile: stat %s: %w", live, stErr)
		}
		dst := filepath.Join(backupRoot, name)
		if err := os.Rename(live, dst); err != nil {
			if copyErr := copyPath(live, dst); copyErr != nil {
				return fmt.Errorf("caddycompile: backup %s: rename: %v; copy: %w", name, err, copyErr)
			}
			_ = os.RemoveAll(live)
		}
	}

	// Promote temp artifacts into live.
	for _, name := range generatedArtifacts {
		src := filepath.Join(tempDir, name)
		if _, stErr := os.Lstat(src); stErr != nil {
			if os.IsNotExist(stErr) {
				continue
			}
			return fmt.Errorf("caddycompile: stat temp %s: %w", name, stErr)
		}
		dst := filepath.Join(outputRoot, name)
		if err := os.Rename(src, dst); err != nil {
			// Cross-device fallback: copy then remove.
			if copyErr := copyPath(src, dst); copyErr != nil {
				return fmt.Errorf("caddycompile: publish %s: rename: %v; copy: %w", name, err, copyErr)
			}
			_ = os.RemoveAll(src)
		}
	}
	return nil
}

func restoreBackup(outputRoot, backupRoot string) error {
	for _, name := range generatedArtifacts {
		live := filepath.Join(outputRoot, name)
		_ = os.RemoveAll(live)
		bak := filepath.Join(backupRoot, name)
		if _, err := os.Lstat(bak); err != nil {
			continue
		}
		if err := os.Rename(bak, live); err != nil {
			if copyErr := copyPath(bak, live); copyErr != nil {
				return copyErr
			}
		}
	}
	return nil
}

func copyPath(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return copyDir(src, dst)
	}
	return copyFile(src, dst)
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyDir(s, d); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(s, d); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// cleanDir removes files under path; creates path if missing (Python clean_directory).
func cleanDir(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := filepath.Join(path, e.Name())
		if e.IsDir() {
			continue
		}
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}

func safeCaddyFilename(name string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = 64
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '_' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if len(out) > maxLen {
		out = out[:maxLen]
	}
	return out
}

func cleanGeneratedCaddyText(text string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(ln, " \t\r")
	}
	body := strings.Join(lines, "\n")
	for strings.Contains(body, "\n\n\n") {
		body = strings.ReplaceAll(body, "\n\n\n", "\n\n")
	}
	body = strings.Trim(body, "\n")
	if body == "" {
		return ""
	}
	return body + "\n"
}

func writeCaddyFile(path, content string) error {
	content = cleanGeneratedCaddyText(content)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
