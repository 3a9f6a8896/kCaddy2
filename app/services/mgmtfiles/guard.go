package mgmtfiles

import (
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/contract"
)

// PathGuard evaluates protected-path rules for mgmt file explorer mutations.
type PathGuard struct {
	redirectorRel string
}

// NewPathGuard constructs a guard. redirectorRel is the redirector YAML path relative to
// the runtime root (e.g. config/kcaddy.yaml).
func NewPathGuard(redirectorRel string) *PathGuard {
	return &PathGuard{redirectorRel: strings.TrimSpace(redirectorRel)}
}

// IsProtected reports whether delete/rename/move/duplicate are forbidden for relPath.
func (g *PathGuard) IsProtected(root contract.MgmtFileRootId, relPath string) bool {
	relPath = normalizeRelPath(relPath)
	if relPath == "" {
		return true
	}
	if g.redirectorRel != "" && root == contract.Config && relPath == g.redirectorRel {
		return true
	}
	if g.redirectorRel != "" && root == contract.Config && relPath == filepath.Base(g.redirectorRel) {
		return true
	}
	if hasProtectedPrefix(relPath) {
		return true
	}
	if isEngagementStorePath(relPath) {
		return true
	}
	if hasBuildTempName(filepath.Base(relPath)) {
		return true
	}
	return hasKcaddySegment(relPath)
}

// IsWriteForbidden reports whether write/upload is forbidden for relPath.
func (g *PathGuard) IsWriteForbidden(root contract.MgmtFileRootId, relPath string) bool {
	relPath = normalizeRelPath(relPath)
	if relPath == "" {
		return true
	}
	if isGlobalLoggerPath(relPath) {
		return true
	}
	if relPath == "Caddyfile" || strings.HasPrefix(relPath, "helpers/") || relPath == "helpers" ||
		strings.HasPrefix(relPath, "sites-enabled/") || relPath == "sites-enabled" {
		return true
	}
	if isEngagementStorePath(relPath) {
		return true
	}
	if hasBuildTempName(filepath.Base(relPath)) {
		return true
	}
	return false
}

// isEngagementStorePath reports whether relPath is a scenario-store file the
// store owns and must mutate only through its own atomic, soft-delete path: one
// engagement's state.json, or anything under its scenarios/, templates/ or
// .trash/ directories. It is deliberately narrow — it never matches
// engagements.json, an engagement's kcaddy.yaml, its kcaddyd.log, or any other
// path under the engagement directory (www/, logs/, assets/, …).
func isEngagementStorePath(relPath string) bool {
	segs := pathSegments(relPath)
	if len(segs) < 3 || segs[0] != "engagements" {
		return false
	}
	// segs[1] is the single engagement-id segment; segs[2] is the store entry.
	switch segs[2] {
	case "state.json":
		return len(segs) == 3
	case "scenarios", "templates", ".trash":
		return true // the directory itself and anything below it
	default:
		return false
	}
}

func normalizeRelPath(path string) string {
	path = strings.Trim(path, "/")
	path = strings.ReplaceAll(path, "\\", "/")
	return path
}

func hasProtectedPrefix(relPath string) bool {
	if relPath == "Caddyfile" {
		return true
	}
	if strings.HasPrefix(relPath, "helpers/") || relPath == "helpers" {
		return true
	}
	if strings.HasPrefix(relPath, "sites-enabled/") || relPath == "sites-enabled" {
		return true
	}
	if isGlobalLoggerPath(relPath) {
		return true
	}
	return false
}

func isGlobalLoggerPath(relPath string) bool {
	return strings.HasPrefix(relPath, "global-logger/") || relPath == "global-logger" ||
		strings.HasPrefix(relPath, "logs/global-logger/") || relPath == "logs/global-logger"
}

func hasBuildTempName(name string) bool {
	return strings.HasPrefix(name, ".kcaddy_build_") || strings.HasPrefix(name, ".kcaddy_bak_")
}

func hasKcaddySegment(relPath string) bool {
	for _, seg := range pathSegments(relPath) {
		if seg == "kcaddy" {
			return true
		}
	}
	return false
}
