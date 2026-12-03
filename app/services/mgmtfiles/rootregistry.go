package mgmtfiles

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
)

const (
	runtimeRootLabel = "kCaddy runtime"
	defaultConfigSeg = "config"
)

type rootEntry struct {
	id        contract.MgmtFileRootId
	label     string
	absPath   string
	available bool
}

// RootRegistry resolves hardcoded mgmt file roots once at init.
type RootRegistry struct {
	entries map[contract.MgmtFileRootId]rootEntry
	guard   *PathGuard
	base    string
}

// NewRootRegistry resolves the runtime filesystem root from KCADDY_ROOT, paths.root, or the
// redirector config location (globallogger pattern).
func NewRootRegistry(configPath string, doc *caddyconfig.Document) (*RootRegistry, error) {
	configPath = strings.TrimSpace(configPath)
	if doc == nil {
		loaded, err := globallogger.LoadRedirectorDocument(configPath)
		if err != nil {
			return nil, err
		}
		doc = loaded
	}
	if configPath == "" {
		configPath = strings.TrimSpace(os.Getenv(globallogger.EnvRedirectorConfig))
		if configPath == "" {
			configPath = "config/kcaddy.yaml"
		}
	}

	base := resolveBase(configPath, doc)
	redirectorRel := resolveRedirectorRel(base, configPath)

	if base == "" {
		return &RootRegistry{
			entries: map[contract.MgmtFileRootId]rootEntry{
				contract.Config: {id: contract.Config, label: runtimeRootLabel, available: false},
			},
			guard: NewPathGuard(redirectorRel),
			base:  "",
		}, nil
	}

	reg := &RootRegistry{
		entries: make(map[contract.MgmtFileRootId]rootEntry, 1),
		guard:   NewPathGuard(redirectorRel),
		base:    base,
	}

	reg.entries[contract.Config] = rootEntry{
		id:        contract.Config,
		label:     runtimeRootLabel,
		absPath:   base,
		available: proveRootAvailable(base, base),
	}
	return reg, nil
}

func resolveBase(configPath string, doc *caddyconfig.Document) string {
	if v := strings.TrimSpace(os.Getenv("KCADDY_ROOT")); v != "" {
		return filepath.Clean(v)
	}
	if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Root) != "" {
		return filepath.Clean(strings.TrimSpace(doc.Paths.Root))
	}
	configPath = strings.TrimSpace(configPath)
	if configPath == "" {
		return ""
	}
	absConfig, err := filepath.Abs(configPath)
	if err != nil {
		absConfig = filepath.Clean(configPath)
	}
	configSeg := defaultConfigSeg
	if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.ConfigDir) != "" {
		configSeg = strings.Trim(strings.TrimSpace(doc.Paths.ConfigDir), "/")
	}
	parent := filepath.Base(filepath.Dir(absConfig))
	if parent == filepath.Base(configSeg) {
		return filepath.Clean(filepath.Dir(filepath.Dir(absConfig)))
	}
	return filepath.Clean(filepath.Dir(absConfig))
}

func resolveRedirectorRel(base, configPath string) string {
	configPath = strings.TrimSpace(configPath)
	if base == "" || configPath == "" {
		return filepath.Base(configPath)
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		absBase = filepath.Clean(base)
	}
	absConfig, err := filepath.Abs(configPath)
	if err != nil {
		absConfig = filepath.Clean(configPath)
	}
	rel, err := filepath.Rel(absBase, absConfig)
	if err != nil {
		return filepath.Base(configPath)
	}
	return filepath.ToSlash(rel)
}

// proveRootAvailable verifies the resolved root exists and is contained under base (P8).
func proveRootAvailable(base, absRoot string) bool {
	if !pathContained(base, absRoot) {
		return false
	}
	r, err := os.OpenRoot(absRoot)
	if err != nil {
		return false
	}
	defer r.Close()
	info, err := r.Lstat(".")
	if err != nil || !info.IsDir() {
		return false
	}
	return true
}

func pathContained(base, child string) bool {
	base = filepath.Clean(base)
	child = filepath.Clean(child)
	rel, err := filepath.Rel(base, child)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// Guard returns the shared path guard for protected-path evaluation.
func (r *RootRegistry) Guard() *PathGuard {
	if r == nil {
		return NewPathGuard("")
	}
	return r.guard
}

// ListRoots returns the root catalog for GET /mgmt/files/roots.
func (r *RootRegistry) ListRoots() []contract.MgmtFileRoot {
	if r == nil {
		return nil
	}
	e, ok := r.entries[contract.Config]
	if !ok {
		return nil
	}
	return []contract.MgmtFileRoot{{
		Id:        e.id,
		Label:     e.label,
		Available: e.available,
	}}
}

// OpenJail opens a jail for rootID when that root is available.
func (r *RootRegistry) OpenJail(rootID contract.MgmtFileRootId) (*Jail, error) {
	if r == nil {
		return nil, ErrRootsUnavailable
	}
	e, ok := r.entries[rootID]
	if !ok || !e.available || strings.TrimSpace(e.absPath) == "" {
		return nil, ErrRootsUnavailable
	}
	j, err := OpenJail(e.absPath)
	if err != nil {
		return nil, fmt.Errorf("mgmtfiles: open jail %s: %w", rootID, err)
	}
	return j, nil
}

// Entry returns metadata for a root id.
func (r *RootRegistry) Entry(rootID contract.MgmtFileRootId) (rootEntry, bool) {
	if r == nil {
		return rootEntry{}, false
	}
	e, ok := r.entries[rootID]
	return e, ok
}
