package caddycompile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const stateFileName = ".kcaddy_state"

// BuildState tracks config SHA256 beside the config file.
type BuildState struct {
	ConfigPath string
	StateFile  string
	Hash       string // last calculated or stored; filled by ShouldRebuild / Update
	CheckedAt  time.Time
}

// NewBuildState resolves .kcaddy_state beside configPath.
func NewBuildState(configPath string) *BuildState {
	abs := configPath
	if a, err := filepath.Abs(configPath); err == nil {
		abs = a
	}
	return &BuildState{
		ConfigPath: abs,
		StateFile:  filepath.Join(filepath.Dir(abs), stateFileName),
	}
}

// HashBytes returns SHA256 hex of config bytes.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ShouldRebuild reports whether emit must run. force always rebuilds.
func (s *BuildState) ShouldRebuild(configBytes []byte, force bool) bool {
	s.CheckedAt = time.Now().UTC()
	s.Hash = HashBytes(configBytes)
	if force {
		return true
	}
	stored, err := s.readStored()
	if err != nil || stored == "" {
		return true
	}
	return stored != s.Hash
}

func (s *BuildState) readStored() (string, error) {
	b, err := os.ReadFile(s.StateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// Update writes the current config hash to .kcaddy_state.
func (s *BuildState) Update(configBytes []byte) error {
	if s.Hash == "" {
		s.Hash = HashBytes(configBytes)
	}
	if err := os.MkdirAll(filepath.Dir(s.StateFile), 0o755); err != nil {
		return fmt.Errorf("caddycompile: mkdir state dir: %w", err)
	}
	tmp := s.StateFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(s.Hash+"\n"), 0o644); err != nil {
		return fmt.Errorf("caddycompile: write state temp: %w", err)
	}
	if err := os.Rename(tmp, s.StateFile); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("caddycompile: publish state: %w", err)
	}
	return nil
}
