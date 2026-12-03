package globallogger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Service queries on-disk global-logger JSONL via DuckDB (when built with -tags duckdb).
type Service struct {
	mu      sync.RWMutex
	logDir  string // …/global-logger
	sites   SiteIndex
	dbPath  string // optional cache; empty → in-memory per open
	useFile bool   // when true, open dbPath as file-backed DuckDB
}

// Option configures Service.
type Option func(*Service)

// WithLogDir sets the global-logger directory (contains *.jsonl).
func WithLogDir(dir string) Option {
	return func(s *Service) { s.logDir = dir }
}

// WithSiteIndex sets sitename→group metadata.
func WithSiteIndex(idx SiteIndex) Option {
	return func(s *Service) {
		if idx == nil {
			s.sites = SiteIndex{}
			return
		}
		s.sites = idx
	}
}

// WithCachePath sets the optional DuckDB cache file. Empty uses in-memory.
func WithCachePath(path string) Option {
	return func(s *Service) {
		s.dbPath = path
		s.useFile = strings.TrimSpace(path) != ""
	}
}

// New constructs a Service. Call List/Get/Count; duckdb builds open DuckDB, stub builds return ErrNotBuilt.
func New(opts ...Option) *Service {
	s := &Service{sites: SiteIndex{}}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SetLogDir updates the JSONL directory (thread-safe).
func (s *Service) SetLogDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logDir = dir
}

// SetSiteIndex replaces the sitename→group index (thread-safe).
func (s *Service) SetSiteIndex(idx SiteIndex) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx == nil {
		s.sites = SiteIndex{}
		return
	}
	s.sites = idx
}

// LogDir returns the configured global-logger directory.
func (s *Service) LogDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.logDir
}

func (s *Service) snapshot() (logDir string, sites SiteIndex, dbPath string, useFile bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sites = SiteIndex{}
	for k, v := range s.sites {
		sites[k] = v
	}
	return s.logDir, sites, s.dbPath, s.useFile
}

func normalizeListParams(p ListParams) ListParams {
	if p.Stream == "" {
		p.Stream = StreamAudit
	}
	if p.Limit <= 0 {
		p.Limit = DefaultLimit
	}
	if p.Limit > MaxLimit {
		p.Limit = MaxLimit
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	if p.Cursor != "" {
		// Prefer cursor over offset when both set (OpenAPI).
		if off, err := decodeCursor(p.Cursor); err == nil {
			p.Offset = off
		}
	}
	return p
}

func listJSONLFiles(logDir string, stream Stream) ([]string, error) {
	if strings.TrimSpace(logDir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(logDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("globallogger: read log dir: %w", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		_, st := siteAndStreamFromFilename(name)
		switch stream {
		case StreamAll:
			out = append(out, filepath.Join(logDir, name))
		case StreamWAF:
			if st == StreamWAF {
				out = append(out, filepath.Join(logDir, name))
			}
		default: // audit
			if st == StreamAudit {
				out = append(out, filepath.Join(logDir, name))
			}
		}
	}
	return out, nil
}

// missingDirWarning is returned when the log directory is absent.
const missingDirWarning = "global-logger directory missing or unreadable"

// List/Get/Count are defined in service_stub.go (!duckdb) and service_duckdb.go (duckdb).
