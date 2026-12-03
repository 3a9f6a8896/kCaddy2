package mgmt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("mgmt: not found")
	ErrConflict = errors.New("mgmt: conflict")
)

// WizardDraft is the guided wizard document (OpenAPI WizardDraft).
type WizardDraft struct {
	ID            uuid.UUID      `json:"id"`
	Version       int            `json:"version"`
	SchemaVersion int            `json:"schema_version"`
	Title         string         `json:"title,omitempty"`
	Notes         string         `json:"notes,omitempty"`
	ActiveSection *string        `json:"active_section"`
	TemplatesRef  []string       `json:"templates_ref,omitempty"`
	PackagesRef   []string       `json:"packages_ref,omitempty"`
	Sections      map[string]any `json:"sections"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     *time.Time     `json:"deleted_at"`
}

// LogEntry is one Global Logger row (OpenAPI MgmtLog).
type LogEntry struct {
	ID            uuid.UUID      `json:"id"`
	Method        string         `json:"method"`
	Path          string         `json:"path"`
	Querystring   string         `json:"querystring,omitempty"`
	UserAgent     string         `json:"user_agent,omitempty"`
	RemoteIP      string         `json:"remote_ip,omitempty"`
	Referrer      string         `json:"referrer,omitempty"`
	HeaderCount   int32          `json:"header_count,omitempty"`
	JA4           string         `json:"ja4,omitempty"`
	Site          *string        `json:"site"`
	SiteGroup     *string        `json:"site_group"`
	StatusCode    *int32         `json:"status_code"`
	DurationMs    *int32         `json:"duration_ms"`
	HeadersSample map[string]any `json:"headers_sample,omitempty"`
	Tags          []string       `json:"tags,omitempty"`
	RequestID     *string        `json:"request_id"`
	BytesIn       *int64         `json:"bytes_in"`
	BytesOut      *int64         `json:"bytes_out"`
	TLSVersion    *string        `json:"tls_version"`
	Host          *string        `json:"host"`
	OccurredAt    time.Time      `json:"occurred_at"`
	CreatedAt     time.Time      `json:"created_at"`
	DeletedAt     *time.Time     `json:"deleted_at"`
}

// Service is the transport-agnostic mgmt Console backend.
type Service struct {
	mu       sync.RWMutex
	draftDir string
	logs     []LogEntry // memory-mode only
	db       *store.DB  // nil = memory Logger

	kcaddyConfigPath string
	caddy            CaddyDaemon // nil → control/processes return ErrCaddyUnreachable
}

// New constructs a memory-mode Service. draftDir defaults under XDG_STATE_HOME/kcaddy/mgmt.
func New(draftDir string) (*Service, error) {
	s, err := newBase(draftDir)
	if err != nil {
		return nil, err
	}
	s.SeedLogs()
	return s, nil
}

// NewWithConfigPath constructs a Service with redirector kcaddy.yaml path + optional daemon client.
func NewWithConfigPath(draftDir, kcaddyConfigPath string, caddy CaddyDaemon) (*Service, error) {
	s, err := newBase(draftDir)
	if err != nil {
		return nil, err
	}
	s.kcaddyConfigPath = kcaddyConfigPath
	s.caddy = caddy
	s.SeedLogs()
	return s, nil
}

// NewWithDB constructs a Service whose Global Logger reads/writes Postgres mgmt_logs.
func NewWithDB(draftDir string, db *store.DB) (*Service, error) {
	s, err := newBase(draftDir)
	if err != nil {
		return nil, err
	}
	s.db = db
	return s, nil
}

// NewWithDBAndConfig constructs a DB-backed Service with kcaddy.yaml path + daemon client.
func NewWithDBAndConfig(draftDir, kcaddyConfigPath string, caddy CaddyDaemon, db *store.DB) (*Service, error) {
	s, err := newBase(draftDir)
	if err != nil {
		return nil, err
	}
	s.db = db
	s.kcaddyConfigPath = kcaddyConfigPath
	s.caddy = caddy
	return s, nil
}

func newBase(draftDir string) (*Service, error) {
	if draftDir == "" {
		state := os.Getenv("XDG_STATE_HOME")
		if state == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			state = filepath.Join(home, ".local", "state")
		}
		draftDir = filepath.Join(state, "kcaddy", "mgmt")
	}
	if err := os.MkdirAll(draftDir, 0o700); err != nil {
		return nil, fmt.Errorf("mgmt draft dir: %w", err)
	}
	return &Service{draftDir: draftDir}, nil
}

func (s *Service) draftPath() string {
	return filepath.Join(s.draftDir, "wizard-draft.json")
}

func defaultDraft() (WizardDraft, error) {
	now := time.Now().UTC()
	id, err := uuid.NewV7()
	if err != nil {
		return WizardDraft{}, err
	}
	return WizardDraft{
		ID:            id,
		Version:       1,
		SchemaVersion: 1,
		Title:         "default",
		Sections: map[string]any{
			"global_caddy":     map[string]any{},
			"main_caddyfile":   map[string]any{},
			"reverse_proxies":  map[string]any{},
			"response_headers": map[string]any{},
			"helpers":          map[string]any{},
			"sites":            map[string]any{},
		},
		TemplatesRef: []string{},
		PackagesRef:  []string{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

func (s *Service) GetWizardDraft(_ context.Context) (WizardDraft, error) {
	path := s.draftPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			d, err := defaultDraft()
			if err != nil {
				return WizardDraft{}, err
			}
			if err := s.writeDraft(d); err != nil {
				return WizardDraft{}, err
			}
			return d, nil
		}
		return WizardDraft{}, err
	}
	var d WizardDraft
	if err := json.Unmarshal(data, &d); err != nil {
		return WizardDraft{}, err
	}
	return d, nil
}

func (s *Service) PutWizardDraft(_ context.Context, in WizardDraft) (WizardDraft, error) {
	cur, err := s.GetWizardDraft(context.Background())
	if err != nil {
		return WizardDraft{}, err
	}
	if in.Version != 0 && in.Version != cur.Version {
		return WizardDraft{}, ErrConflict
	}
	now := time.Now().UTC()
	in.ID = cur.ID
	if in.ID == uuid.Nil {
		in.ID = cur.ID
	}
	in.Version = cur.Version + 1
	if in.SchemaVersion == 0 {
		in.SchemaVersion = cur.SchemaVersion
	}
	if in.Sections == nil {
		in.Sections = cur.Sections
	}
	in.CreatedAt = cur.CreatedAt
	in.UpdatedAt = now
	if err := s.writeDraft(in); err != nil {
		return WizardDraft{}, err
	}
	return in, nil
}

func (s *Service) writeDraft(d WizardDraft) error {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.draftPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.draftPath())
}

// SeedLogs inserts demo rows when empty (e2e / memory mode).
func (s *Service) SeedLogs() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.logs) > 0 {
		return
	}
	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		id, err := uuid.NewV7()
		if err != nil {
			continue
		}
		site := "example.com"
		sc := int32(200)
		s.logs = append(s.logs, LogEntry{
			ID:          id,
			Method:      "GET",
			Path:        fmt.Sprintf("/demo/%d", i),
			Querystring: "",
			UserAgent:   "kcaddy-e2e",
			RemoteIP:    "127.0.0.1",
			HeaderCount: 4,
			Site:        &site,
			StatusCode:  &sc,
			Tags:        []string{"seed"},
			OccurredAt:  now.Add(-time.Duration(i) * time.Minute),
			CreatedAt:   now,
		})
	}
}

type ListLogsFilter struct {
	Q         string
	Tags      string
	Site      string
	SiteGroup string
	Cursor    string
	Limit     int
}

func (s *Service) ListLogs(ctx context.Context, f ListLogsFilter) ([]LogEntry, *string, error) {
	if s.db != nil {
		return s.dbListLogs(ctx, f)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var out []LogEntry
	for _, e := range s.logs {
		if e.DeletedAt != nil {
			continue
		}
		if f.Site != "" && (e.Site == nil || *e.Site != f.Site) {
			continue
		}
		if f.SiteGroup != "" && (e.SiteGroup == nil || *e.SiteGroup != f.SiteGroup) {
			continue
		}
		if f.Tags != "" {
			want := strings.Split(f.Tags, ",")
			ok := false
			for _, w := range want {
				w = strings.TrimSpace(w)
				for _, t := range e.Tags {
					if t == w {
						ok = true
						break
					}
				}
			}
			if !ok {
				continue
			}
		}
		if f.Q != "" {
			q := strings.ToLower(f.Q)
			blob := strings.ToLower(e.Method + " " + e.Path + " " + e.Querystring + " " + e.UserAgent)
			if e.Host != nil {
				blob += " " + strings.ToLower(*e.Host)
			}
			if !strings.Contains(blob, q) {
				continue
			}
		}
		out = append(out, e)
	}
	if f.Cursor != "" {
		// cursor = last id; skip until after
		idx := -1
		for i, e := range out {
			if e.ID.String() == f.Cursor {
				idx = i
				break
			}
		}
		if idx >= 0 {
			out = out[idx+1:]
		}
	}
	var next *string
	if len(out) > limit {
		n := out[limit-1].ID.String()
		next = &n
		out = out[:limit]
	}
	return out, next, nil
}

func (s *Service) GetLog(ctx context.Context, id uuid.UUID) (LogEntry, error) {
	if s.db != nil {
		return s.dbGetLog(ctx, id)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.logs {
		if e.ID == id && e.DeletedAt == nil {
			return e, nil
		}
	}
	return LogEntry{}, ErrNotFound
}
