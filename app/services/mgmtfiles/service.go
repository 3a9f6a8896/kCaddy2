package mgmtfiles

import (
	"encoding/base64"
	"mime"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	"github.com/3a9f6a8896/kcaddy2/app/contract"
	"go.uber.org/zap"
)

const (
	// MaxListEntries caps directory entries returned per List call.
	MaxListEntries = 10_000

	// MaxListDuration caps wall-clock scan time per List call (mirror sourcefiles.go).
	MaxListDuration = 2 * time.Second

	// MaxContentBytes is the hard read/write cap (1 MiB).
	MaxContentBytes = 1 << 20

	listScanBatch = 512
)

// Service implements path-jailed mgmt file list/read/mutation operations.
type Service struct {
	registry   *RootRegistry
	logger     *zap.Logger
	listenHost string
	limiter    *mutationLimiter
}

// ServiceOption configures optional Service behavior.
type ServiceOption func(*Service)

// WithLogger attaches a zap logger for mutation audit events (P5).
func WithLogger(logger *zap.Logger) ServiceOption {
	return func(s *Service) {
		s.logger = logger
	}
}

// WithListenHost sets the server listen host for the mutation bind gate (P16).
func WithListenHost(host string) ServiceOption {
	return func(s *Service) {
		s.listenHost = strings.TrimSpace(host)
	}
}

// WithMutationRateLimit sets per-IP mutation rate limit (rps ≤ 0 disables).
func WithMutationRateLimit(rps float64) ServiceOption {
	return func(s *Service) {
		if rps <= 0 {
			s.limiter = nil
			return
		}
		burst := maxInt(1, int(rps*2))
		s.limiter = newMutationLimiter(rps, burst)
	}
}

// NewService constructs a Service from a resolved RootRegistry.
func NewService(registry *RootRegistry, opts ...ServiceOption) *Service {
	s := &Service{
		registry:   registry,
		listenHost: "127.0.0.1",
		limiter:    newMutationLimiter(DefaultMutationRateRPS, maxInt(1, int(DefaultMutationRateRPS*2))),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Service) mutationsAllowed() bool {
	return config.MgmtFsMutationsAllowed(s.listenHost)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Registry exposes the underlying root registry.
func (s *Service) Registry() *RootRegistry {
	if s == nil {
		return nil
	}
	return s.registry
}

// ListRoots returns the filesystem root catalog.
func (s *Service) ListRoots() []contract.MgmtFileRoot {
	if s == nil || s.registry == nil {
		return nil
	}
	return s.registry.ListRoots()
}

// List lists directory entries under path within root.
func (s *Service) List(root contract.MgmtFileRootId, path, q string) (*contract.MgmtFileList, error) {
	if s == nil || s.registry == nil {
		return nil, ErrRootsUnavailable
	}
	path = normalizeRelPath(path)
	if err := ValidateRelPath(path); err != nil {
		return nil, err
	}
	jail, err := s.registry.OpenJail(root)
	if err != nil {
		return nil, err
	}
	defer jail.Close()

	dir, err := jail.OpenDir(path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	guard := s.registry.Guard()
	q = strings.TrimSpace(q)
	deadline := time.Now().Add(MaxListDuration)
	entries := make([]contract.FsEntry, 0, 32)
	scanned := 0
	truncated := false

	for {
		if scanned >= MaxListEntries || time.Now().After(deadline) {
			truncated = true
			break
		}
		batch, readErr := dir.ReadDir(listScanBatch)
		for _, ent := range batch {
			scanned++
			name := ent.Name()
			if q != "" && !strings.Contains(name, q) {
				continue
			}
			childPath := joinRel(path, name)
			entry, buildErr := buildFsEntry(jail, guard, root, childPath, name)
			if buildErr != nil {
				if buildErr == ErrForbidden {
					continue
				}
				return nil, buildErr
			}
			entries = append(entries, entry)
			if len(entries) >= MaxListEntries {
				truncated = true
				break
			}
		}
		if truncated || readErr != nil || len(batch) < listScanBatch {
			break
		}
	}

	out := &contract.MgmtFileList{
		Root: root,
		Path: path,
		Data: entries,
	}
	if truncated {
		out.Truncated = &truncated
		w := "listing truncated by entry or time cap"
		out.Warning = &w
	}
	return out, nil
}

// Read returns file content for path within root (≤ MaxContentBytes).
func (s *Service) Read(root contract.MgmtFileRootId, path string) (*contract.MgmtFileContent, error) {
	if s == nil || s.registry == nil {
		return nil, ErrRootsUnavailable
	}
	path = normalizeRelPath(path)
	if path == "" {
		return nil, ErrBadPath
	}
	if err := ValidateRelPath(path); err != nil {
		return nil, err
	}
	jail, err := s.registry.OpenJail(root)
	if err != nil {
		return nil, err
	}
	defer jail.Close()

	info, err := jail.LstatEntry(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrNotFound
	}
	size := info.Size()
	if size > MaxContentBytes {
		return nil, ErrPayloadTooLarge
	}

	data, err := jail.ReadFileBytes(path)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxContentBytes {
		return nil, ErrPayloadTooLarge
	}

	guard := s.registry.Guard()
	encoding := contract.Utf8
	content := string(data)
	if !utf8.Valid(data) {
		encoding = contract.Base64
		content = base64.StdEncoding.EncodeToString(data)
	}

	mimeType := mimeTypeFor(path, data)
	writable := !guard.IsWriteForbidden(root, path)

	out := &contract.MgmtFileContent{
		Root:     root,
		Path:     path,
		Encoding: encoding,
		Content:  content,
		Size:     size,
		Mime:     mimeType,
		Writable: &writable,
	}
	return out, nil
}

func buildFsEntry(jail *Jail, guard *PathGuard, root contract.MgmtFileRootId, relPath, name string) (contract.FsEntry, error) {
	info, err := jail.LstatEntry(relPath)
	if err != nil {
		return contract.FsEntry{}, err
	}
	kind := contract.File
	if info.IsDir() {
		kind = contract.Dir
	}
	size := info.Size()
	mtime := info.ModTime().UTC()
	protected := guard.IsProtected(root, relPath)
	downloadable := kind == contract.File
	mimeType := mimeTypeFor(relPath, nil)

	entry := contract.FsEntry{
		Path:      relPath,
		Name:      name,
		Kind:      kind,
		Protected: protected,
		Size:      &size,
		Mtime:     &mtime,
		Mime:      mimeType,
	}
	if downloadable {
		entry.Downloadable = &downloadable
	}
	return entry, nil
}

func mimeTypeFor(path string, data []byte) *string {
	ext := filepath.Ext(path)
	if ext != "" {
		if t := mime.TypeByExtension(ext); t != "" {
			return &t
		}
	}
	if len(data) > 0 {
		if t := mime.TypeByExtension(filepath.Ext(path)); t != "" {
			return &t
		}
	}
	return nil
}
