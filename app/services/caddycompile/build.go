package caddycompile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

// Options controls Build. Force rebuilds even when .kcaddy_state matches.
// Path overrides are optional; unset fields resolve from Document.paths / config dir.
type Options struct {
	ConfigPath string
	Force      bool
	OutputRoot string
	WWWDir     string
	LogDir     string
	AssetsDir  string
}

// Result is the outcome of Build (CLI maps to exit 0/1/2).
type Result struct {
	Valid      bool
	Built      bool
	Skipped    bool
	Issues     []caddyconfig.Issue
	ConfigHash string
	OutputRoot string
}

// Build validates config, optionally skips via BuildState, renders generators into
// a sibling temp directory, atomically publishes, then writes .kcaddy_state.
// Refuses all output writes when blocking (non-warning) Issues are present.
// Warnings (e.g. custom_caddyfile_no_coraza_inject) do not refuse the build.
func Build(opts Options) (*Result, error) {
	if strings.TrimSpace(opts.ConfigPath) == "" {
		return nil, fmt.Errorf("caddycompile: ConfigPath required")
	}
	data, err := os.ReadFile(opts.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("caddycompile: read config: %w", err)
	}

	doc, issues := caddyconfig.DecodeAndValidate(data)
	res := &Result{Issues: issues, ConfigHash: HashBytes(data)}
	if hasBlockingIssues(issues) {
		res.Valid = false
		return res, nil
	}
	res.Valid = true

	if warn := customCaddyfileNoCorazaWarn(doc.Caddyfile); warn != nil {
		res.Issues = append(res.Issues, *warn)
	}

	force := opts.Force
	if doc != nil && doc.ForceRebuild != nil && *doc.ForceRebuild {
		force = true
	}
	state := NewBuildState(opts.ConfigPath)
	if !state.ShouldRebuild(data, force) {
		res.Skipped = true
		res.Built = false
		res.ConfigHash = state.Hash
		paths := resolvePaths(opts.ConfigPath, doc, opts)
		res.OutputRoot = paths.OutputRoot
		return res, nil
	}

	paths := resolvePaths(opts.ConfigPath, doc, opts)
	res.OutputRoot = paths.OutputRoot
	res.ConfigHash = state.Hash

	// Stage under OutputRoot so renames stay on one filesystem (Docker volume mount roots).
	if err := os.MkdirAll(paths.OutputRoot, 0o755); err != nil {
		return res, fmt.Errorf("caddycompile: mkdir output: %w", err)
	}
	tempDir, err := os.MkdirTemp(paths.OutputRoot, ".kcaddy_build_*")
	if err != nil {
		return res, fmt.Errorf("caddycompile: mkdir temp: %w", err)
	}
	defer os.RemoveAll(tempDir)

	if err := os.MkdirAll(paths.WWWDir, 0o755); err != nil {
		return res, fmt.Errorf("caddycompile: mkdir www: %w", err)
	}
	if err := os.MkdirAll(paths.LogDir, 0o755); err != nil {
		return res, fmt.Errorf("caddycompile: mkdir log: %w", err)
	}
	if err := ensureGlobalLoggerDir(paths.LogDir, corazaOrDefault(doc)); err != nil {
		return res, err
	}

	if err := runGenerators(doc, opts.ConfigPath, paths, tempDir); err != nil {
		return res, err
	}

	if err := publishAtomic(paths.OutputRoot, tempDir); err != nil {
		return res, err
	}

	if err := ensureEmptySignatureLists(paths.AssetsDir); err != nil {
		return res, err
	}

	if err := state.Update(data); err != nil {
		return res, err
	}

	res.Built = true
	res.Skipped = false
	return res, nil
}

func runGenerators(doc *caddyconfig.Document, configPath string, paths Paths, tempDir string) error {
	if err := generateCaddyfile(doc, configPath, paths, tempDir); err != nil {
		return err
	}
	if err := generateHeaders(doc, tempDir); err != nil {
		return err
	}
	if err := generateFilters(doc, tempDir, paths.AssetsDir); err != nil {
		return err
	}
	if err := generateMatchers(doc, tempDir); err != nil {
		return err
	}
	if err := generateReverseProxy(doc, tempDir); err != nil {
		return err
	}
	if err := generateSites(doc, tempDir, paths); err != nil {
		return err
	}
	return nil
}

// GlobalLoggerDir returns the on-disk audit directory under logDir (exported for tests).
func GlobalLoggerDir(logDir string) string {
	return filepath.Join(logDir, globalLoggerDirName)
}
