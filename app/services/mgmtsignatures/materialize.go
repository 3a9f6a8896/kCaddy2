package mgmtsignatures

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
)

const (
	listFileMode       os.FileMode = 0o640
	listDirMode        os.FileMode = 0o750
	materializeTimeout             = 60 * time.Second
	defaultMinInterval             = 5 * time.Second
)

var listKinds = []string{kindIP, kindUA, kindJA4}

// ReloadClient is the caddydclient.Client Reload surface (force).
type ReloadClient interface {
	Reload(ctx context.Context, force bool) (caddydclient.ReloadResponse, error)
}

// MaterializeDeps wires the materializer.
type MaterializeDeps struct {
	Catalog           Catalog
	Reloader          ReloadClient
	AssetsDir         string
	ControlBindAllows func() bool
	MinInterval       time.Duration
	Now               func() time.Time
}

type rendered struct {
	kind  string
	body  []byte
	stats KindStats
	path  string
	hash  string
}

func setLastError(st *api.MgmtSignatureMaterializeStatus, code, message string) {
	st.LastError = &struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{Code: code, Message: message}
}

// Materializer writes {assets}/signatures/{ip,ua,ja4}.caddy and Reload(force).
type Materializer struct {
	cat       Catalog
	reloader  ReloadClient
	assetsDir string
	control   func() bool
	minInt    time.Duration
	now       func() time.Time

	runMu     sync.Mutex
	statusMu  sync.Mutex
	status    api.MgmtSignatureMaterializeStatus
	dirty     atomic.Bool
	scheduled atomic.Bool
	lastStart time.Time
	startMu   sync.Mutex
}

// NewMaterializer constructs a single-flight materializer.
func NewMaterializer(deps MaterializeDeps) *Materializer {
	now := deps.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	minInt := deps.MinInterval
	if minInt == 0 {
		minInt = defaultMinInterval
	}
	if deps.MinInterval < 0 {
		minInt = 0
	}
	return &Materializer{
		cat:       deps.Catalog,
		reloader:  deps.Reloader,
		assetsDir: strings.TrimSpace(deps.AssetsDir),
		control:   deps.ControlBindAllows,
		minInt:    minInt,
		now:       now,
		status:    idleMaterializeStatus(),
	}
}

func idleMaterializeStatus() api.MgmtSignatureMaterializeStatus {
	return api.MgmtSignatureMaterializeStatus{
		State: api.MgmtSignatureMaterializeStatusStateIdle,
	}
}

// Status returns a copy of the last snapshot.
func (m *Materializer) Status() api.MgmtSignatureMaterializeStatus {
	if m == nil {
		return idleMaterializeStatus()
	}
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	return m.status
}

func (m *Materializer) setStatus(st api.MgmtSignatureMaterializeStatus) {
	m.statusMu.Lock()
	m.status = st
	m.statusMu.Unlock()
}

// RequestAsync sets dirty and schedules one coalesced Run after minInterval (Q6).
func (m *Materializer) RequestAsync(reason string) {
	if m == nil || (m.reloader == nil && m.assetsDir == "") {
		return
	}
	m.dirty.Store(true)
	if !m.scheduled.CompareAndSwap(false, true) {
		return
	}
	go m.scheduledRun()
}

func (m *Materializer) scheduledRun() {
	defer m.scheduled.Store(false)
	m.startMu.Lock()
	wait := m.minInt - time.Since(m.lastStart)
	m.startMu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
	if !m.dirty.Load() {
		return
	}
	_, err := m.Run(context.Background())
	if errors.Is(err, ErrMaterializeInProgress) {
		m.RequestAsync("coalesced")
		return
	}
	if m.dirty.Load() {
		m.RequestAsync("dirty")
	}
}

// Run computes, writes three files, and Reload(force=true). Single-flight.
func (m *Materializer) Run(ctx context.Context) (api.MgmtSignatureMaterializeStatus, error) {
	if m == nil {
		return idleMaterializeStatus(), ErrDatabaseRequired
	}
	if !m.runMu.TryLock() {
		return m.Status(), ErrMaterializeInProgress
	}
	defer m.runMu.Unlock()
	m.dirty.Store(false)
	m.startMu.Lock()
	m.lastStart = time.Now()
	m.startMu.Unlock()

	st := m.Status()
	st.State = api.MgmtSignatureMaterializeStatusStateRunning
	now := m.now().UTC()
	st.LastRunAt = &now
	m.setStatus(st)

	if m.control != nil && !m.control() {
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "control_bind_required", "materialize requires mgmt control bind")
		m.setStatus(st)
		return st, nil
	}
	if m.cat == nil {
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "database_required", "signatures catalog requires postgres")
		m.setStatus(st)
		return st, ErrDatabaseRequired
	}

	ctx, cancel := context.WithTimeout(ctx, materializeTimeout)
	defer cancel()

	rows, err := m.cat.ListBlockSetCandidates(ctx)
	if err != nil {
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "database_required", "signatures catalog requires postgres")
		m.setStatus(st)
		return st, err
	}
	set := ComputeBlockSet(rows)
	dir, err := m.listDir()
	if err != nil {
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "config_unreadable", "could not resolve signature list directory")
		m.setStatus(st)
		return st, ErrAssetsWrite
	}
	if err := os.MkdirAll(dir, listDirMode); err != nil {
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "assets_write_failed", "could not create signature list directory")
		m.setStatus(st)
		return st, ErrAssetsWrite
	}

	files := make([]rendered, 0, 3)
	for _, kind := range listKinds {
		entries := entriesFor(set, kind)
		kept, truncated := CapEntries(kind, entries)
		values := make([]string, 0, len(kept))
		for _, e := range kept {
			values = append(values, e.Value)
		}
		body, stats := RenderList(kind, values)
		stats.Truncated += truncated
		path := filepath.Join(dir, kind+".caddy")
		files = append(files, rendered{kind: kind, body: body, stats: stats, path: path, hash: sha256Hex(body)})
	}

	st.Kinds.Ip = toKindStats(files[0])
	st.Kinds.Ua = toKindStats(files[1])
	st.Kinds.Ja4 = toKindStats(files[2])

	if hashesMatch(files) {
		skipped := true
		st.State = api.MgmtSignatureMaterializeStatusStateOk
		st.LastError = nil
		lr := toLastReload(now, caddydclient.ReloadResponse{}, 0, true, nil)
		lr.Skipped = &skipped
		st.LastReload = lr
		m.setStatus(st)
		return st, nil
	}

	for _, f := range files {
		snapshotPrev(f.path)
	}
	for _, f := range files {
		if err := writeAtomicList(dir, f.kind+".caddy", f.body); err != nil {
			cleanupTemps(dir)
			restoreAll(files)
			st.State = api.MgmtSignatureMaterializeStatusStateError
			setLastError(&st, "assets_write_failed", "could not write signature list files")
			m.setStatus(st)
			return st, ErrAssetsWrite
		}
	}
	cleanupTemps(dir)

	if m.reloader == nil {
		restoreAll(files)
		st = statusFromDisk(st, files)
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "daemon_unreachable", "kcaddyd not reachable on caddyd.sock")
		m.setStatus(st)
		return st, ErrDaemonUnreachable
	}

	start := time.Now()
	resp, err := m.reloader.Reload(ctx, true)
	dur := time.Since(start).Milliseconds()
	refused, unreachable := classifyReload(resp, err)
	if unreachable {
		restoreAll(files)
		st = statusFromDisk(st, files)
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "daemon_unreachable", "kcaddyd not reachable on caddyd.sock")
		summary := "kcaddyd not reachable on caddyd.sock"
		st.LastReload = toLastReload(now, resp, dur, false, &summary)
		m.setStatus(st)
		return st, ErrDaemonUnreachable
	}
	if refused {
		restoreAll(files)
		st = statusFromDisk(st, files)
		st.State = api.MgmtSignatureMaterializeStatusStateError
		setLastError(&st, "reload_refused", "caddy reload refused")
		summary := resp.ErrorSummary
		if summary == "" {
			summary = "reload refused"
		}
		st.LastReload = toLastReload(now, resp, dur, false, &summary)
		m.setStatus(st)
		return st, ErrReloadRefused
	}
	dropPrev(files)
	st.State = api.MgmtSignatureMaterializeStatusStateOk
	st.LastError = nil
	st.LastReload = toLastReload(now, resp, dur, true, nil)
	m.setStatus(st)
	return st, nil
}

func entriesFor(set BlockSet, kind string) []Entry {
	switch kind {
	case kindIP:
		return set.IP
	case kindUA:
		return set.UA
	default:
		return set.JA4
	}
}

func toKindStats(f rendered) api.MgmtSignatureMaterializeKindStats {
	return api.MgmtSignatureMaterializeKindStats{
		Bytes:          f.stats.Bytes,
		Count:          f.stats.Count,
		DroppedInvalid: f.stats.DroppedInvalid,
		DroppedUnsafe:  f.stats.DroppedUnsafe,
		Path:           f.path,
		Sha256:         f.hash,
		Truncated:      f.stats.Truncated,
	}
}

func hashesMatch(files []rendered) bool {
	for _, f := range files {
		onDisk, err := os.ReadFile(f.path)
		if err != nil {
			return false
		}
		if sha256Hex(onDisk) != f.hash {
			return false
		}
	}
	return true
}

func statusFromDisk(st api.MgmtSignatureMaterializeStatus, files []rendered) api.MgmtSignatureMaterializeStatus {
	for i, f := range files {
		onDisk, err := os.ReadFile(f.path)
		if err != nil {
			onDisk = []byte(emptyListLine)
		}
		ks := api.MgmtSignatureMaterializeKindStats{
			Bytes:          int64(len(onDisk)),
			Count:          f.stats.Count,
			DroppedInvalid: f.stats.DroppedInvalid,
			DroppedUnsafe:  f.stats.DroppedUnsafe,
			Path:           f.path,
			Sha256:         sha256Hex(onDisk),
			Truncated:      f.stats.Truncated,
		}
		switch i {
		case 0:
			st.Kinds.Ip = ks
		case 1:
			st.Kinds.Ua = ks
		default:
			st.Kinds.Ja4 = ks
		}
	}
	return st
}

func snapshotPrev(live string) {
	data, err := os.ReadFile(live)
	if err != nil {
		return
	}
	_ = os.WriteFile(live+".prev", data, listFileMode)
}

func restoreAll(files []rendered) {
	for _, f := range files {
		restorePrev(f.path)
	}
}

func restorePrev(live string) {
	prev := live + ".prev"
	data, err := os.ReadFile(prev)
	if err != nil {
		_ = os.WriteFile(live, []byte(emptyListLine), listFileMode)
		return
	}
	_ = os.WriteFile(live, data, listFileMode)
}

func dropPrev(files []rendered) {
	for _, f := range files {
		_ = os.Remove(f.path + ".prev")
	}
}

func writeAtomicList(dir, name string, body []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(body); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Chmod(listFileMode); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		return err
	}
	ok = true
	return nil
}

func cleanupTemps(dir string) {
	matches, err := filepath.Glob(filepath.Join(dir, ".*.caddy.*"))
	if err != nil {
		return
	}
	for _, p := range matches {
		if strings.HasSuffix(p, ".prev") {
			continue
		}
		_ = os.Remove(p)
	}
}

func classifyReload(resp caddydclient.ReloadResponse, err error) (refused, unreachable bool) {
	if err == nil {
		return !resp.OK, false
	}
	if errors.Is(err, caddydclient.ErrUnreachable) {
		return false, true
	}
	var httpErr *caddydclient.HTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == 409 {
		return true, false
	}
	if !resp.OK {
		return true, false
	}
	return false, true
}

func toLastReload(at time.Time, resp caddydclient.ReloadResponse, dur int64, ok bool, summary *string) *struct {
	At           time.Time `json:"at"`
	ConfigSha256 string    `json:"config_sha256"`
	DurationMs   int64     `json:"duration_ms"`
	ErrorSummary *string   `json:"error_summary"`
	Ok           bool      `json:"ok"`
	Skipped      *bool     `json:"skipped,omitempty"`
} {
	if dur == 0 && resp.DurationMs != 0 {
		dur = resp.DurationMs
	}
	return &struct {
		At           time.Time `json:"at"`
		ConfigSha256 string    `json:"config_sha256"`
		DurationMs   int64     `json:"duration_ms"`
		ErrorSummary *string   `json:"error_summary"`
		Ok           bool      `json:"ok"`
		Skipped      *bool     `json:"skipped,omitempty"`
	}{
		At:           at,
		ConfigSha256: resp.ConfigSHA256,
		DurationMs:   dur,
		ErrorSummary: summary,
		Ok:           ok,
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (m *Materializer) listDir() (string, error) {
	if m.assetsDir != "" {
		return filepath.Join(m.assetsDir, "signatures"), nil
	}
	doc, err := globallogger.LoadRedirectorDocument("")
	if err != nil {
		return "", err
	}
	configPath := strings.TrimSpace(os.Getenv(globallogger.EnvRedirectorConfig))
	if configPath == "" {
		configPath = "config/kcaddy.yaml"
	}
	return filepath.Join(resolveAssetsDir(configPath, doc), "signatures"), nil
}

func resolveAssetsDir(configPath string, doc *caddyconfig.Document) string {
	out := filepath.Dir(configPath)
	if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Root) != "" {
		out = strings.TrimSpace(doc.Paths.Root)
	}
	seg := "assets"
	if doc != nil && doc.Paths != nil && strings.TrimSpace(doc.Paths.Assets) != "" {
		seg = strings.Trim(strings.TrimSpace(doc.Paths.Assets), "/")
	}
	return filepath.Join(out, seg)
}
