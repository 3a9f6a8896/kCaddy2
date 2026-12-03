// Package framework loads the compile-time framework manifest.
package framework

import (
	_ "embed"
	"fmt"

	"gopkg.in/yaml.v3"
)

//go:embed manifest.yaml
var manifestYAML []byte

// ModuleSpec describes a single module's scaffold/runtime/edition membership.
type ModuleSpec struct {
	Scaffold bool     `yaml:"scaffold"`
	Runtime  bool     `yaml:"runtime"`
	Editions []string `yaml:"editions"`
}

// EditionsConfig declares which editions exist and which one is active.
type EditionsConfig struct {
	Active    string   `yaml:"active"`
	Available []string `yaml:"available"`
}

// CLIConfig lists enabled CLI modules (kept for backward compat).
type CLIConfig struct {
	Modules map[string]bool `yaml:"modules"`
}

// Manifest describes compile-time framework capabilities.
type Manifest struct {
	Editions EditionsConfig        `yaml:"editions"`
	Modules  map[string]ModuleSpec `yaml:"modules"`
	CLI      CLIConfig             `yaml:"cli"`
}

// Load reads the embedded framework manifest.
func Load() (*Manifest, error) {
	var m Manifest
	if err := yaml.Unmarshal(manifestYAML, &m); err != nil {
		return nil, fmt.Errorf("parse framework manifest: %w", err)
	}
	if err := m.validate(); err != nil {
		return nil, fmt.Errorf("invalid framework manifest: %w", err)
	}
	return &m, nil
}

func (m *Manifest) validate() error {
	available := make(map[string]bool, len(m.Editions.Available))
	for _, e := range m.Editions.Available {
		available[e] = true
	}
	if m.Editions.Active != "" && !available[m.Editions.Active] {
		return fmt.Errorf("active edition %q not in available list %v", m.Editions.Active, m.Editions.Available)
	}
	for name, mod := range m.Modules {
		for _, e := range mod.Editions {
			if !available[e] {
				return fmt.Errorf("module %q references unknown edition %q", name, e)
			}
		}
	}
	return nil
}

// ActiveEdition returns the currently active edition name.
func (m *Manifest) ActiveEdition() string {
	if m == nil {
		return ""
	}
	return m.Editions.Active
}

// EditionModules returns the names of modules that belong to the given edition.
func (m *Manifest) EditionModules(edition string) []string {
	if m == nil {
		return nil
	}
	var out []string
	for name, mod := range m.Modules {
		for _, e := range mod.Editions {
			if e == edition {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// ScaffoldKeep reports whether the named module should be included when scaffolding.
func (m *Manifest) ScaffoldKeep(name string) bool {
	if m == nil || m.Modules == nil {
		return false
	}
	mod, ok := m.Modules[name]
	return ok && mod.Scaffold
}

// RuntimeEnabled reports whether the named module has its runtime flag set.
func (m *Manifest) RuntimeEnabled(name string) bool {
	if m == nil || m.Modules == nil {
		return false
	}
	mod, ok := m.Modules[name]
	return ok && mod.Runtime
}

// ModuleEnabled reports whether a module is both runtime-enabled and in the active edition.
// Existing callers at cli/root.go compile unchanged.
func (m *Manifest) ModuleEnabled(name string) bool {
	if m == nil || m.Modules == nil {
		return false
	}
	if !m.RuntimeEnabled(name) {
		return false
	}
	mod, ok := m.Modules[name]
	if !ok {
		return false
	}
	active := m.ActiveEdition()
	for _, e := range mod.Editions {
		if e == active {
			return true
		}
	}
	return false
}
