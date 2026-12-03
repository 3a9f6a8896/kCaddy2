package mgmtsignatures

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

// AsyncMaterializer is the materialize debounce hook (Q6). Recording never waits on it.
type AsyncMaterializer interface {
	RequestAsync(reason string)
}

// TailStats summarizes one RunOnce pass.
type TailStats struct {
	Files   int
	Lines   int
	Good    int
	Bad     int
	Events  int
	Skipped int
	Upserts int
}

// TailerDeps wires the JSONL tailer.
type TailerDeps struct {
	Catalog      Catalog
	DB           *store.DB
	LogDir       string
	Document     *caddyconfig.Document
	Materializer AsyncMaterializer
	Now          func() time.Time
}

// Tailer tails global-logger JSONL into the signatures catalog (River signatures.tail).
type Tailer struct {
	cat    Catalog
	db     *store.DB
	logDir string
	doc    *caddyconfig.Document
	mat    AsyncMaterializer
	now    func() time.Time

	mu      sync.Mutex
	lastRun time.Time
	lastErr error
}

// NewTailer constructs a tailer. LogDir/Document empty → resolved each tick.
func NewTailer(deps TailerDeps) *Tailer {
	now := deps.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Tailer{
		cat:    deps.Catalog,
		db:     deps.DB,
		logDir: deps.LogDir,
		doc:    deps.Document,
		mat:    deps.Materializer,
		now:    now,
	}
}

func (t *Tailer) clock() time.Time {
	if t == nil || t.now == nil {
		return time.Now().UTC()
	}
	return t.now().UTC()
}

// LastRunAt is zero until the first RunOnce.
func (t *Tailer) LastRunAt() time.Time {
	if t == nil {
		return time.Time{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.lastRun
}

// LastError is the last tick failure (nil on success / missing dir).
func (t *Tailer) LastError() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.lastErr
}

// RunOnce tails each audit JSONL once. Inode shrink/rotate copied from globallogger.deriveFile.
func (t *Tailer) RunOnce(ctx context.Context) (TailStats, error) {
	var stats TailStats
	if t == nil || t.cat == nil {
		return stats, nil
	}
	if !t.mu.TryLock() {
		return stats, nil
	}
	defer t.mu.Unlock()

	doc, logDir, err := t.resolve(ctx)
	if err != nil {
		t.lastRun = t.clock()
		t.lastErr = err
		return stats, err
	}
	t.lastErr = nil
	t.lastRun = t.clock()
	if logDir == "" {
		return stats, nil
	}

	entries, err := os.ReadDir(logDir)
	if err != nil {
		if os.IsNotExist(err) {
			return stats, nil
		}
		t.lastErr = err
		return stats, fmt.Errorf("mgmtsignatures: list %q: %w", logDir, err)
	}

	hp := caddyconfig.DefaultHoneypotConfig()
	if doc != nil && doc.Honeypot != nil {
		hp = *doc.Honeypot
	}
	sites := map[string]*caddyconfig.SiteConfig{}
	if doc != nil {
		for i := range doc.Sites {
			sites[doc.Sites[i].Sitename] = &doc.Sites[i]
		}
	}

	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !globallogger.IsAuditJSONL(name) {
			continue
		}
		site, _ := globallogger.SiteAndStreamFromFilename(name)
		stats.Files++
		fileStats, err := t.tailFile(ctx, logDir, site, name, hp, sites[site])
		stats.Lines += fileStats.Lines
		stats.Good += fileStats.Good
		stats.Bad += fileStats.Bad
		stats.Events += fileStats.Events
		stats.Skipped += fileStats.Skipped
		stats.Upserts += fileStats.Upserts
		if err != nil {
			t.lastErr = err
			return stats, err
		}
	}
	if stats.Bad > 0 && t.mat != nil && os.Getenv("KCADDY_E2E_DEFER_TAIL_MATERIALIZE") != "1" {
		t.mat.RequestAsync("tailer")
	}
	return stats, nil
}

func (t *Tailer) resolve(_ context.Context) (*caddyconfig.Document, string, error) {
	doc := t.doc
	if doc == nil {
		loaded, err := globallogger.LoadRedirectorDocument("")
		if err != nil {
			return nil, "", err
		}
		doc = loaded
	}
	logDir := t.logDir
	if logDir == "" {
		logDir = globallogger.ResolveGlobalLoggerDir("", doc)
	}
	return doc, logDir, nil
}

func (t *Tailer) tailFile(ctx context.Context, logDir, site, name string, hp caddyconfig.HoneypotConfig, siteCfg *caddyconfig.SiteConfig) (TailStats, error) {
	var stats TailStats
	err := t.withTx(ctx, func(cat Catalog) error {
		s, err := t.tailFileTx(ctx, cat, logDir, site, name, hp, siteCfg)
		stats = s
		return err
	})
	return stats, err
}

func (t *Tailer) withTx(ctx context.Context, fn func(Catalog) error) error {
	if t.db != nil {
		tx, err := t.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		err = fn(gen.New(tx))
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		return tx.Commit()
	}
	if txc, ok := t.cat.(TxCatalog); ok {
		return txc.InTx(ctx, fn)
	}
	return fn(t.cat)
}

func (t *Tailer) tailFileTx(ctx context.Context, cat Catalog, logDir, site, name string, hp caddyconfig.HoneypotConfig, siteCfg *caddyconfig.SiteConfig) (TailStats, error) {
	var stats TailStats
	auditPath := filepath.Join(logDir, name)
	fi, err := os.Stat(auditPath)
	if err != nil {
		if os.IsNotExist(err) {
			return stats, nil
		}
		return stats, err
	}
	inode := int64(globallogger.FileInode(fi))
	cur, err := cat.GetSignatureTailCursor(ctx, site)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return stats, err
	}
	if errors.Is(err, sql.ErrNoRows) {
		cur = gen.SignatureTailCursor{Site: site}
	}
	if cur.Inode != 0 && inode != 0 && cur.Inode != inode {
		cur.ByteOffset = 0
	}
	if fi.Size() < cur.ByteOffset {
		cur.ByteOffset = 0
	}
	cur.Inode = inode

	f, err := os.Open(auditPath)
	if err != nil {
		return stats, err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(cur.ByteOffset, io.SeekStart); err != nil {
		return stats, err
	}

	br := bufio.NewReader(f)
	pos := cur.ByteOffset
	var lastLineAt sql.NullTime
	participates := hp.Participates(site)
	uaHeader := hp.UAHeaderFor(siteCfg)

	for {
		line, err := br.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return stats, err
		}
		if err == io.EOF {
			break
		}
		pos += int64(len(line))
		trim := bytes.TrimSpace(line)
		if len(trim) == 0 {
			continue
		}
		stats.Lines++
		row, parseErr := globallogger.ParseAuditLine(trim)
		if parseErr != nil {
			stats.Skipped++
			continue
		}
		lastLineAt = sql.NullTime{Time: row.Ts, Valid: !row.Ts.IsZero()}
		honeypotBad := participates && hp.TriggerMatches(row.Path)
		ua := row.Header(uaHeader)
		if ua == "" {
			ua = row.UserAgent
		}
		hits := globallogger.HitsFromParsed(site, row.ClientIP, ua, row.JA4, row.Ts, row.JA4Overridden, row.JA4OverrideHeader)
		for _, hit := range hits {
			us, err := t.upsertHit(ctx, cat, hit, honeypotBad, site, row.Path)
			if err != nil {
				return stats, err
			}
			stats.Upserts += us.Upserts
			stats.Good += us.Good
			stats.Bad += us.Bad
			stats.Events += us.Events
		}
	}

	_, err = cat.UpsertSignatureTailCursor(ctx, gen.UpsertSignatureTailCursorParams{
		Site:       site,
		Inode:      inode,
		ByteOffset: pos,
		LastLineAt: lastLineAt,
		UpdatedAt:  t.clock(),
	})
	return stats, err
}

func (t *Tailer) upsertHit(ctx context.Context, cat Catalog, hit globallogger.FingerprintHit, honeypotBad bool, site, path string) (TailStats, error) {
	var stats TailStats
	now := t.clock()
	seenAt := hit.SeenAt
	if seenAt.IsZero() {
		seenAt = now
	}
	existing, err := cat.GetSignatureByKindValue(ctx, gen.GetSignatureByKindValueParams{Kind: hit.Kind, Value: hit.Value})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return stats, err
	}

	if errors.Is(err, sql.ErrNoRows) {
		id, err := uuid.NewV7()
		if err != nil {
			return stats, err
		}
		verdict, origin := verdictGood, originIngest
		if honeypotBad {
			verdict, origin = verdictBad, originHoneypot
		}
		ja4a, ja4b, ja4c := splitJA4IfKind(hit.Kind, hit.Value)
		row, err := cat.InsertSignature(ctx, gen.InsertSignatureParams{
			ID:                id,
			Kind:              hit.Kind,
			Value:             hit.Value,
			ClientValue:       sql.NullString{String: hit.Value, Valid: true},
			Verdict:           verdict,
			Mode:              modeNotDetect,
			Origin:            origin,
			FirstSeenAt:       seenAt,
			LastSeenAt:        seenAt,
			LastSeenSite:      nullString(site),
			SeenCount:         1,
			Ja4A:              nullString(ja4a),
			Ja4B:              nullString(ja4b),
			Ja4C:              nullString(ja4c),
			Ja4Overridden:     hit.JA4Overridden,
			Ja4OverrideHeader: nullString(hit.JA4OverrideHeader),
			CreatedAt:         now,
			UpdatedAt:         now,
		})
		if err != nil {
			return stats, err
		}
		stats.Upserts = 1
		if honeypotBad {
			stats.Bad = 1
			if err := t.appendHoneypotEvent(ctx, cat, row, "", site, path); err != nil {
				return stats, err
			}
			stats.Events = 1
		} else {
			stats.Good = 1
		}
		return stats, nil
	}

	if existing.DeletedAt.Valid {
		restored, err := cat.RestoreSignature(ctx, gen.RestoreSignatureParams{
			LastSeenAt:   seenAt,
			LastSeenSite: nullString(site),
			UpdatedAt:    now,
			ID:           existing.ID,
		})
		if err != nil {
			return stats, err
		}
		existing = restored
		stats.Upserts = 1
	} else {
		touched, err := cat.TouchSignatureSeen(ctx, gen.TouchSignatureSeenParams{
			LastSeenAt:   seenAt,
			LastSeenSite: nullString(site),
			UpdatedAt:    now,
			ID:           existing.ID,
		})
		if err != nil {
			return stats, err
		}
		existing = touched
		stats.Upserts = 1
	}

	if existing.Origin == originManual {
		if honeypotBad {
			// manual never clobbered; still an upsert (touch)
			return stats, nil
		}
		stats.Good = 1
		return stats, nil
	}

	if honeypotBad {
		prev := existing.Verdict
		if existing.Verdict != verdictBad {
			badRow, err := cat.SetSignatureVerdictBad(ctx, gen.SetSignatureVerdictBadParams{UpdatedAt: now, ID: existing.ID})
			if err != nil {
				return stats, err
			}
			existing = badRow
		}
		if existing.Origin != originHoneypot {
			if err := cat.StampSignatureOrigin(ctx, gen.StampSignatureOriginParams{
				Origin: originHoneypot, UpdatedAt: now, ID: existing.ID,
			}); err != nil {
				return stats, err
			}
			existing.Origin = originHoneypot
		}
		stats.Bad = 1
		if prev != verdictBad {
			if err := t.appendHoneypotEvent(ctx, cat, existing, prev, site, path); err != nil {
				return stats, err
			}
			stats.Events = 1
		}
		return stats, nil
	}

	stats.Good = 1
	return stats, nil
}

func (t *Tailer) appendHoneypotEvent(ctx context.Context, cat Catalog, row gen.Signature, previous, site, path string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	now := t.clock()
	prev := sql.NullString{}
	if previous != "" {
		prev = sql.NullString{String: previous, Valid: true}
	}
	_, err = cat.InsertSignatureEvent(ctx, gen.InsertSignatureEventParams{
		ID:              id,
		SignatureID:     row.ID,
		Kind:            row.Kind,
		Value:           row.Value,
		Verdict:         verdictBad,
		PreviousVerdict: prev,
		Origin:          originHoneypot,
		Site:            nullString(site),
		Path:            nullString(path),
		OccurredAt:      now,
		CreatedAt:       now,
	})
	return err
}

func (t *Tailer) statusPayload() *struct {
	Cursors   []api.MgmtSignatureHoneypotTailerCursor `json:"cursors"`
	LastError *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"last_error"`
	LastRunAt *time.Time `json:"last_run_at"`
} {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	lastRun, lastErr := t.lastRun, t.lastErr
	t.mu.Unlock()
	if lastRun.IsZero() {
		return nil
	}
	out := &struct {
		Cursors   []api.MgmtSignatureHoneypotTailerCursor `json:"cursors"`
		LastError *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"last_error"`
		LastRunAt *time.Time `json:"last_run_at"`
	}{
		Cursors: []api.MgmtSignatureHoneypotTailerCursor{},
	}
	run := lastRun.UTC()
	out.LastRunAt = &run
	if lastErr != nil {
		code := "config_unreadable"
		if errors.Is(lastErr, sql.ErrConnDone) {
			code = "database_unavailable"
		}
		out.LastError = &struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{Code: code, Message: lastErr.Error()}
	}
	if t.cat != nil {
		rows, err := t.cat.ListSignatureTailCursors(context.Background())
		if err == nil {
			for _, row := range rows {
				out.Cursors = append(out.Cursors, api.MgmtSignatureHoneypotTailerCursor{
					Offset:    row.ByteOffset,
					Site:      row.Site,
					UpdatedAt: row.UpdatedAt.UTC(),
				})
			}
		}
	}
	return out
}
