package mgmtsignatures

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

const ingestTimeout = 60 * time.Second

const (
	originManual  = "manual"
	originIngest  = "ingest"
	originImport  = "import"
	verdictGood   = "good"
	modeNotDetect = "not_detect"
)

// Deps wires catalog storage and the globallogger fingerprint port.
type Deps struct {
	DB                *store.DB
	Catalog           Catalog
	Source            FingerprintSource
	Now               func() time.Time
	Root              string
	Reloader          ReloadClient
	AssetsDir         string
	ControlBindAllows func() bool
	MinInterval       time.Duration
	TailerLogDir      string
	TailerDocument    *caddyconfig.Document
}

// Service is the signatures catalog domain (not mgmt.Service).
type Service struct {
	cat      Catalog
	source   FingerprintSource
	now      func() time.Time
	root     string
	ingestMu sync.Mutex
	mat      *Materializer
	tailer   *Tailer
	retain   *Retention
}

// New constructs a catalog service. Nil Catalog/DB is empty-safe for list/get.
func New(deps Deps) *Service {
	cat := deps.Catalog
	if cat == nil && deps.DB != nil {
		cat = deps.DB.Q()
	}
	now := deps.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	root := strings.TrimSpace(deps.Root)
	if root == "" {
		root, _ = os.Getwd()
	}
	s := &Service{cat: cat, source: deps.Source, now: now, root: root}
	s.mat = NewMaterializer(MaterializeDeps{
		Catalog:           cat,
		Reloader:          deps.Reloader,
		AssetsDir:         deps.AssetsDir,
		ControlBindAllows: deps.ControlBindAllows,
		MinInterval:       deps.MinInterval,
		Now:               now,
	})
	s.tailer = NewTailer(TailerDeps{
		Catalog:      cat,
		DB:           deps.DB,
		LogDir:       deps.TailerLogDir,
		Document:     deps.TailerDocument,
		Materializer: s.mat,
		Now:          now,
	})
	s.retain = NewRetention(RetentionDeps{
		Catalog:  cat,
		Document: deps.TailerDocument,
		Now:      now,
	})
	return s
}

func (s *Service) catalog() Catalog {
	if s == nil {
		return nil
	}
	return s.cat
}

func (s *Service) clock() time.Time {
	if s == nil || s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}

func (s *Service) requestAsync(reason string) {
	if s == nil || s.mat == nil {
		return
	}
	s.mat.RequestAsync(reason)
}

// TailOnce runs one signatures.tail tick.
func (s *Service) TailOnce(ctx context.Context) (TailStats, error) {
	if s == nil || s.tailer == nil {
		return TailStats{}, nil
	}
	return s.tailer.RunOnce(ctx)
}

// RetainOnce runs one signatures.retain tick.
func (s *Service) RetainOnce(ctx context.Context) error {
	if s == nil || s.retain == nil {
		return nil
	}
	_, err := s.retain.Run(ctx)
	return err
}

// RequestAsync marks the block-set dirty and schedules a coalesced materialize.
func (s *Service) RequestAsync(reason string) {
	s.requestAsync(reason)
}

// Materialize runs a synchronous materialize (POST /materialize).
func (s *Service) Materialize(ctx context.Context) (api.MgmtSignatureMaterializeStatus, error) {
	if s == nil || s.mat == nil {
		return api.MgmtSignatureMaterializeStatus{}, ErrDatabaseRequired
	}
	return s.mat.Run(ctx)
}

// MaterializeStatus returns the last materialize snapshot.
func (s *Service) MaterializeStatus() api.MgmtSignatureMaterializeStatus {
	if s == nil || s.mat == nil {
		return idleMaterializeStatus()
	}
	return s.mat.Status()
}

// List returns a keyset page of live signatures.
func (s *Service) List(ctx context.Context, params api.ListMgmtSignaturesParams) (api.MgmtSignatureList, error) {
	limit := clampLimit(params.Limit)
	out := api.MgmtSignatureList{Data: []api.MgmtSignature{}, Limit: limit, NextCursor: nil}
	var cursor *keysetCursor
	if params.Cursor != nil && strings.TrimSpace(string(*params.Cursor)) != "" {
		cur, err := decodeKeysetCursor(string(*params.Cursor))
		if err != nil {
			return api.MgmtSignatureList{}, ErrInvalidCursor
		}
		cursor = &cur
	}
	cat := s.catalog()
	if cat == nil {
		return out, nil
	}

	arg := gen.ListLiveSignaturesParams{
		PageLimit: limit + 1,
	}
	if params.Kind != nil {
		arg.Kind = sql.NullString{String: string(*params.Kind), Valid: true}
	}
	if params.Verdict != nil {
		arg.Verdict = sql.NullString{String: string(*params.Verdict), Valid: true}
	}
	if params.Mode != nil {
		arg.Mode = sql.NullString{String: string(*params.Mode), Valid: true}
	}
	if params.Q != nil {
		arg.Q = sql.NullString{String: *params.Q, Valid: true}
	}
	if params.LastSeenSite != nil {
		arg.LastSeenSite = sql.NullString{String: *params.LastSeenSite, Valid: true}
	}
	if params.Ja4A != nil {
		arg.Ja4A = sql.NullString{String: *params.Ja4A, Valid: true}
	}
	if params.Ja4B != nil {
		arg.Ja4B = sql.NullString{String: *params.Ja4B, Valid: true}
	}
	if params.Ja4C != nil {
		arg.Ja4C = sql.NullString{String: *params.Ja4C, Valid: true}
	}
	if params.OnBlacklist != nil {
		arg.OnBlacklist = sql.NullBool{Bool: *params.OnBlacklist, Valid: true}
	}
	if params.OnWhitelist != nil {
		arg.OnWhitelist = sql.NullBool{Bool: *params.OnWhitelist, Valid: true}
	}
	if cursor != nil {
		arg.CursorLastSeenAt = sql.NullTime{Time: cursor.LastSeenAt, Valid: true}
		arg.CursorID = cursor.ID
	}

	rows, err := cat.ListLiveSignatures(ctx, arg)
	if err != nil {
		return api.MgmtSignatureList{}, err
	}
	if int32(len(rows)) > limit {
		last := rows[limit-1]
		c := encodeKeysetCursor(last.LastSeenAt, last.ID)
		out.NextCursor = &c
		rows = rows[:limit]
	}
	out.Data = make([]api.MgmtSignature, 0, len(rows))
	for _, row := range rows {
		out.Data = append(out.Data, toListItem(row))
	}
	return out, nil
}

// Get returns one live signature with memberships.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (api.MgmtSignatureDetail, error) {
	if s.catalog() == nil {
		return api.MgmtSignatureDetail{}, ErrNotFound
	}
	return s.toDetail(ctx, id)
}

// Create inserts a manual catalog row. Duplicate live pair is conflict; tombstone is restored.
func (s *Service) Create(ctx context.Context, body api.MgmtSignatureCreate) (api.MgmtSignatureDetail, error) {
	cat := s.catalog()
	if cat == nil {
		return api.MgmtSignatureDetail{}, ErrDatabaseRequired
	}
	kind := strings.TrimSpace(string(body.Kind))
	value := strings.TrimSpace(body.Value)
	if kind == "" || value == "" || !body.Kind.Valid() {
		return api.MgmtSignatureDetail{}, ErrBadRequest
	}
	now := s.clock()
	existing, err := cat.GetSignatureByKindValue(ctx, gen.GetSignatureByKindValueParams{Kind: kind, Value: value})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return api.MgmtSignatureDetail{}, err
	}
	if err == nil {
		if !existing.DeletedAt.Valid {
			return api.MgmtSignatureDetail{}, ErrConflict
		}
		_, err := cat.RestoreSignature(ctx, gen.RestoreSignatureParams{
			LastSeenAt:   now,
			LastSeenSite: existing.LastSeenSite,
			UpdatedAt:    now,
			ID:           existing.ID,
		})
		if err != nil {
			return api.MgmtSignatureDetail{}, err
		}
		return s.toDetail(ctx, existing.ID)
	}

	verdict := verdictGood
	if body.Verdict != nil && body.Verdict.Valid() {
		verdict = string(*body.Verdict)
	}
	mode := modeNotDetect
	if body.Mode != nil && body.Mode.Valid() {
		mode = string(*body.Mode)
	}
	client := value
	if body.ClientValue != nil && strings.TrimSpace(*body.ClientValue) != "" {
		client = strings.TrimSpace(*body.ClientValue)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return api.MgmtSignatureDetail{}, err
	}
	ja4a, ja4b, ja4c := splitJA4IfKind(kind, value)
	row, err := cat.InsertSignature(ctx, gen.InsertSignatureParams{
		ID:          id,
		Kind:        kind,
		Value:       value,
		ClientValue: sql.NullString{String: client, Valid: true},
		Verdict:     verdict,
		Mode:        mode,
		Origin:      originManual,
		FirstSeenAt: now,
		LastSeenAt:  now,
		SeenCount:   1,
		Ja4A:        nullString(ja4a),
		Ja4B:        nullString(ja4b),
		Ja4C:        nullString(ja4c),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return api.MgmtSignatureDetail{}, err
	}
	if verdict == verdictBad {
		s.requestAsync("create")
	}
	return s.toDetail(ctx, row.ID)
}

// Patch updates operator labels on a live row.
func (s *Service) Patch(ctx context.Context, id uuid.UUID, body api.MgmtSignaturePatch) (api.MgmtSignatureDetail, error) {
	cat := s.catalog()
	if cat == nil {
		return api.MgmtSignatureDetail{}, ErrDatabaseRequired
	}
	existing, err := cat.GetLiveSignature(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.MgmtSignatureDetail{}, ErrNotFound
		}
		return api.MgmtSignatureDetail{}, err
	}
	patched, err := cat.PatchSignatureLabels(ctx, gen.PatchSignatureLabelsParams{
		Verdict:   optEnum(body.Verdict),
		Mode:      optEnum(body.Mode),
		UpdatedAt: s.clock(),
		ID:        id,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.MgmtSignatureDetail{}, ErrNotFound
		}
		return api.MgmtSignatureDetail{}, err
	}
	if body.Verdict != nil && body.Verdict.Valid() && string(*body.Verdict) != existing.Verdict {
		if err := s.appendEvent(ctx, cat, patched, originManual, existing.Verdict); err != nil {
			return api.MgmtSignatureDetail{}, err
		}
		s.requestAsync("patch")
	}
	return s.toDetail(ctx, id)
}

// Delete soft-deletes a row. Already-tombstoned is success.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	cat := s.catalog()
	if cat == nil {
		return ErrDatabaseRequired
	}
	row, err := cat.GetSignatureByID(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if row.DeletedAt.Valid {
		return nil
	}
	now := s.clock()
	if err := cat.SoftDeleteSignature(ctx, gen.SoftDeleteSignatureParams{
		DeletedAt: sql.NullTime{Time: now, Valid: true},
		UpdatedAt: now,
		ID:        id,
	}); err != nil {
		return err
	}
	s.requestAsync("delete")
	return nil
}

// Ingest distinct-scans FingerprintSource into the catalog. Single-flight.
func (s *Service) Ingest(ctx context.Context) (api.MgmtSignatureIngestResult, error) {
	empty := api.MgmtSignatureIngestResult{}
	if s == nil || s.source == nil {
		return empty, ErrDuckDBRequired
	}
	if !s.ingestMu.TryLock() {
		return empty, ErrIngestInProgress
	}
	defer s.ingestMu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, ingestTimeout)
	defer cancel()

	fps, err := s.source.DistinctFingerprints(ctx)
	if err != nil {
		if errors.Is(err, globallogger.ErrNotBuilt) {
			return empty, ErrDuckDBRequired
		}
		return empty, err
	}
	if len(fps) == 0 {
		return empty, nil
	}
	cat := s.catalog()
	if cat == nil {
		return empty, ErrDatabaseRequired
	}

	var upserted, skipped, restored int32
	for _, fp := range fps {
		n, rest, skip, err := s.upsertFingerprint(ctx, cat, fp)
		if err != nil {
			return empty, err
		}
		upserted += n
		restored += rest
		skipped += skip
	}
	return api.MgmtSignatureIngestResult{
		UpsertedCount: upserted,
		RestoredCount: restored,
		SkippedCount:  skipped,
	}, nil
}

func (s *Service) upsertFingerprint(ctx context.Context, cat Catalog, fp globallogger.Fingerprint) (upserted, restored, skipped int32, err error) {
	kind := strings.TrimSpace(fp.Kind)
	value := strings.TrimSpace(fp.Value)
	if kind == "" || value == "" || kind == "ja4h" {
		return 0, 0, 1, nil
	}
	if kind == globallogger.KindJA4 && !globallogger.ValidJA4(value) {
		return 0, 0, 1, nil
	}
	now := fp.LastSeenAt.UTC()
	if now.IsZero() {
		now = s.clock()
	}
	first := fp.FirstSeenAt.UTC()
	if first.IsZero() {
		first = now
	}

	existing, err := cat.GetSignatureByKindValue(ctx, gen.GetSignatureByKindValueParams{Kind: kind, Value: value})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, 0, err
	}
	if errors.Is(err, sql.ErrNoRows) {
		id, err := uuid.NewV7()
		if err != nil {
			return 0, 0, 0, err
		}
		ja4a, ja4b, ja4c := splitJA4IfKind(kind, value)
		_, err = cat.InsertSignature(ctx, gen.InsertSignatureParams{
			ID:                id,
			Kind:              kind,
			Value:             value,
			ClientValue:       sql.NullString{String: value, Valid: true},
			Verdict:           verdictGood,
			Mode:              modeNotDetect,
			Origin:            originIngest,
			FirstSeenAt:       first,
			LastSeenAt:        now,
			LastSeenSite:      nullString(fp.LastSeenSite),
			SeenCount:         1,
			Ja4A:              nullString(ja4a),
			Ja4B:              nullString(ja4b),
			Ja4C:              nullString(ja4c),
			Ja4Overridden:     fp.JA4Overridden,
			Ja4OverrideHeader: nullString(fp.JA4OverrideHeader),
			CreatedAt:         s.clock(),
			UpdatedAt:         s.clock(),
		})
		if err != nil {
			return 0, 0, 0, err
		}
		return 1, 0, 0, nil
	}

	site := nullString(fp.LastSeenSite)
	if existing.DeletedAt.Valid {
		_, err := cat.RestoreSignature(ctx, gen.RestoreSignatureParams{
			LastSeenAt:   now,
			LastSeenSite: site,
			UpdatedAt:    s.clock(),
			ID:           existing.ID,
		})
		if err != nil {
			return 0, 0, 0, err
		}
		return 1, 1, 0, nil
	}

	// Live row: bump seen. Never flip verdict/mode (including origin=manual).
	_, err = cat.TouchSignatureSeen(ctx, gen.TouchSignatureSeenParams{
		LastSeenAt:   now,
		LastSeenSite: site,
		UpdatedAt:    s.clock(),
		ID:           existing.ID,
	})
	if err != nil {
		return 0, 0, 0, err
	}
	return 1, 0, 0, nil
}

func splitJA4IfKind(kind, value string) (a, b, c string) {
	if kind != globallogger.KindJA4 {
		return "", "", ""
	}
	if !globallogger.ValidJA4(value) {
		return "", "", ""
	}
	parts := strings.Split(value, "_")
	return parts[0], parts[1], parts[2]
}
