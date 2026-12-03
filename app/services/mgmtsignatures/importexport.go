package mgmtsignatures

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

const maxImportItems = 100

type catalogImportItem = struct {
	ClientValue *string                   `json:"client_value,omitempty"`
	Deleted     *bool                     `json:"deleted,omitempty"`
	Kind        api.MgmtSignatureKind     `json:"kind"`
	Mode        *api.MgmtSignatureMode    `json:"mode,omitempty"`
	Origin      *api.MgmtSignatureOrigin  `json:"origin,omitempty"`
	Value       string                    `json:"value"`
	Verdict     *api.MgmtSignatureVerdict `json:"verdict,omitempty"`
}

func listParamsFromExport(p api.ExportMgmtSignaturesParams) api.ListMgmtSignaturesParams {
	return api.ListMgmtSignaturesParams{
		Cursor:       p.Cursor,
		Limit:        p.Limit,
		Kind:         p.Kind,
		Verdict:      p.Verdict,
		Mode:         p.Mode,
		OnBlacklist:  p.OnBlacklist,
		OnWhitelist:  p.OnWhitelist,
		Q:            p.Q,
		LastSeenSite: p.LastSeenSite,
		Ja4A:         p.Ja4A,
		Ja4B:         p.Ja4B,
		Ja4C:         p.Ja4C,
	}
}

func (s *Service) moduleIDBySource(ctx context.Context) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	cat := s.catalog()
	if cat == nil {
		return out, nil
	}
	rows, err := cat.ListSignatureListSources(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.ModuleID
	}
	return out, nil
}

func (s *Service) exportDoc(ctx context.Context, id uuid.UUID, modules map[uuid.UUID]string) (api.MgmtSignatureExport, error) {
	detail, err := s.toDetail(ctx, id)
	if err != nil {
		return api.MgmtSignatureExport{}, err
	}
	mems := make([]api.MgmtSignatureMembership, 0, len(detail.Memberships))
	moduleIDs := make([]string, 0)
	seen := map[string]struct{}{}
	for _, m := range detail.Memberships {
		cp := m
		if mid, ok := modules[uuid.UUID(m.SourceId)]; ok && mid != "" {
			cp.ModuleId = &mid
			if _, dup := seen[mid]; !dup {
				seen[mid] = struct{}{}
				moduleIDs = append(moduleIDs, mid)
			}
		}
		mems = append(mems, cp)
	}
	detail.Memberships = mems
	return api.MgmtSignatureExport{
		Memberships:   &mems,
		ModuleIds:     &moduleIDs,
		SchemaVersion: api.MgmtSignatureExportSchemaVersionN1,
		Signature:     detail,
	}, nil
}

// ExportOne returns a single-row JSON catalog document.
func (s *Service) ExportOne(ctx context.Context, id uuid.UUID) (api.MgmtSignatureExport, error) {
	if s.catalog() == nil {
		return api.MgmtSignatureExport{}, ErrNotFound
	}
	modules, err := s.moduleIDBySource(ctx)
	if err != nil {
		return api.MgmtSignatureExport{}, err
	}
	return s.exportDoc(ctx, id, modules)
}

// ExportPage returns one keyset page of export documents (same filters as list).
func (s *Service) ExportPage(ctx context.Context, params api.ExportMgmtSignaturesParams) (api.MgmtSignatureExportPage, error) {
	list, err := s.List(ctx, listParamsFromExport(params))
	if err != nil {
		return api.MgmtSignatureExportPage{}, err
	}
	out := api.MgmtSignatureExportPage{
		Data:          []api.MgmtSignatureExport{},
		Limit:         list.Limit,
		NextCursor:    list.NextCursor,
		SchemaVersion: api.MgmtSignatureExportPageSchemaVersionN1,
	}
	if len(list.Data) == 0 {
		return out, nil
	}
	modules, err := s.moduleIDBySource(ctx)
	if err != nil {
		return api.MgmtSignatureExportPage{}, err
	}
	out.Data = make([]api.MgmtSignatureExport, 0, len(list.Data))
	for _, row := range list.Data {
		doc, err := s.exportDoc(ctx, uuid.UUID(row.Id), modules)
		if err != nil {
			return api.MgmtSignatureExportPage{}, err
		}
		out.Data = append(out.Data, doc)
	}
	return out, nil
}

// Import upserts up to 100 catalog items on (kind, value), including tombstones.
func (s *Service) Import(ctx context.Context, req api.MgmtSignatureImportRequest) (api.MgmtSignatureImportResult, error) {
	empty := api.MgmtSignatureImportResult{}
	if !req.SchemaVersion.Valid() {
		return empty, ErrBadRequest
	}
	if len(req.Items) > maxImportItems {
		return empty, ErrPayloadTooLarge
	}
	cat := s.catalog()
	if cat == nil {
		return empty, ErrDatabaseRequired
	}
	var imported, skipped, deleted int32
	for _, item := range req.Items {
		imp, skip, del, err := s.importOne(ctx, cat, item)
		if err != nil {
			return empty, err
		}
		imported += imp
		skipped += skip
		deleted += del
	}
	s.requestAsync("import")
	return api.MgmtSignatureImportResult{
		DeletedCount:  deleted,
		ImportedCount: imported,
		SkippedCount:  skipped,
	}, nil
}

func (s *Service) importOne(ctx context.Context, cat Catalog, item catalogImportItem) (imported, skipped, deleted int32, err error) {
	kind := strings.TrimSpace(string(item.Kind))
	value := strings.TrimSpace(item.Value)
	if kind == "" || value == "" || !item.Kind.Valid() {
		return 0, 1, 0, nil
	}
	wantDelete := item.Deleted != nil && *item.Deleted
	existing, lookupErr := cat.GetSignatureByKindValue(ctx, gen.GetSignatureByKindValueParams{Kind: kind, Value: value})
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		return 0, 0, 0, lookupErr
	}
	if errors.Is(lookupErr, sql.ErrNoRows) {
		if wantDelete {
			return 0, 1, 0, nil
		}
		if err := s.insertImported(ctx, cat, item, kind, value); err != nil {
			return 0, 0, 0, err
		}
		return 1, 0, 0, nil
	}

	if existing.Origin == originManual {
		return 0, 1, 0, nil
	}

	if wantDelete {
		if existing.DeletedAt.Valid {
			return 0, 1, 0, nil
		}
		now := s.clock()
		if err := cat.SoftDeleteSignature(ctx, gen.SoftDeleteSignatureParams{
			DeletedAt: sql.NullTime{Time: now, Valid: true},
			UpdatedAt: now,
			ID:        existing.ID,
		}); err != nil {
			return 0, 0, 0, err
		}
		return 0, 0, 1, nil
	}

	if existing.DeletedAt.Valid {
		now := s.clock()
		if _, err := cat.RestoreSignature(ctx, gen.RestoreSignatureParams{
			LastSeenAt:   now,
			LastSeenSite: existing.LastSeenSite,
			UpdatedAt:    now,
			ID:           existing.ID,
		}); err != nil {
			return 0, 0, 0, err
		}
		if err := s.patchImportedLabels(ctx, cat, existing.ID, item); err != nil {
			return 0, 0, 0, err
		}
		return 1, 0, 0, nil
	}

	changed, err := importedLabelsDiffer(existing, item)
	if err != nil {
		return 0, 0, 0, err
	}
	if !changed {
		return 0, 1, 0, nil
	}
	prevVerdict := existing.Verdict
	verdictFlip := item.Verdict != nil && item.Verdict.Valid() && string(*item.Verdict) != existing.Verdict
	if err := s.patchImportedLabels(ctx, cat, existing.ID, item); err != nil {
		return 0, 0, 0, err
	}
	if err := cat.StampSignatureOrigin(ctx, gen.StampSignatureOriginParams{
		Origin:    originImport,
		UpdatedAt: s.clock(),
		ID:        existing.ID,
	}); err != nil {
		return 0, 0, 0, err
	}
	if verdictFlip {
		updated, getErr := cat.GetSignatureByID(ctx, existing.ID)
		if getErr != nil {
			return 0, 0, 0, getErr
		}
		if err := s.appendEvent(ctx, cat, updated, originImport, prevVerdict); err != nil {
			return 0, 0, 0, err
		}
	}
	return 1, 0, 0, nil
}

func (s *Service) insertImported(ctx context.Context, cat Catalog, item catalogImportItem, kind, value string) error {
	now := s.clock()
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	verdict := verdictGood
	if item.Verdict != nil && item.Verdict.Valid() {
		verdict = string(*item.Verdict)
	}
	mode := modeNotDetect
	if item.Mode != nil && item.Mode.Valid() {
		mode = string(*item.Mode)
	}
	client := value
	if item.ClientValue != nil && strings.TrimSpace(*item.ClientValue) != "" {
		client = strings.TrimSpace(*item.ClientValue)
	}
	ja4a, ja4b, ja4c := splitJA4IfKind(kind, value)
	_, err = cat.InsertSignature(ctx, gen.InsertSignatureParams{
		ID:          id,
		Kind:        kind,
		Value:       value,
		ClientValue: sql.NullString{String: client, Valid: true},
		Verdict:     verdict,
		Mode:        mode,
		Origin:      originImport,
		FirstSeenAt: now,
		LastSeenAt:  now,
		SeenCount:   1,
		Ja4A:        nullString(ja4a),
		Ja4B:        nullString(ja4b),
		Ja4C:        nullString(ja4c),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	return err
}

func (s *Service) patchImportedLabels(ctx context.Context, cat Catalog, id uuid.UUID, item catalogImportItem) error {
	if item.Verdict == nil && item.Mode == nil {
		return nil
	}
	_, err := cat.PatchSignatureLabels(ctx, gen.PatchSignatureLabelsParams{
		Verdict:   optEnum(item.Verdict),
		Mode:      optEnum(item.Mode),
		UpdatedAt: s.clock(),
		ID:        id,
	})
	if err != nil && errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func importedLabelsDiffer(existing gen.Signature, item catalogImportItem) (bool, error) {
	if item.Verdict != nil && item.Verdict.Valid() && string(*item.Verdict) != existing.Verdict {
		return true, nil
	}
	if item.Mode != nil && item.Mode.Valid() && string(*item.Mode) != existing.Mode {
		return true, nil
	}
	return false, nil
}
