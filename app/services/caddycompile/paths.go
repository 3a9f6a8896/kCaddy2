package caddycompile

import (
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

// Paths are resolved output locations for one build.
type Paths struct {
	OutputRoot string // Caddyfile + helpers + sites-enabled
	WWWDir     string
	LogDir     string
	AssetsDir  string
}

// resolvePaths applies Options overrides then Document.paths (Python runtime_paths parity).
func resolvePaths(configPath string, doc *caddyconfig.Document, opts Options) Paths {
	out := opts.OutputRoot
	www := opts.WWWDir
	logDir := opts.LogDir
	assets := opts.AssetsDir

	if out == "" {
		out = filepath.Dir(configPath)
		if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Root) != "" {
			out = strings.TrimSpace(doc.Paths.Root)
		}
	}
	base := out
	if www == "" {
		seg := "www"
		if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.WWW) != "" {
			seg = strings.Trim(strings.TrimSpace(doc.Paths.WWW), "/")
		}
		www = filepath.Join(base, seg)
	}
	if logDir == "" {
		seg := "logs"
		if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Log) != "" {
			seg = strings.Trim(strings.TrimSpace(doc.Paths.Log), "/")
		}
		logDir = filepath.Join(base, seg)
	}
	if assets == "" {
		seg := "assets"
		if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Assets) != "" {
			seg = strings.Trim(strings.TrimSpace(doc.Paths.Assets), "/")
		}
		assets = filepath.Join(base, seg)
	}
	return Paths{OutputRoot: out, WWWDir: www, LogDir: logDir, AssetsDir: assets}
}
