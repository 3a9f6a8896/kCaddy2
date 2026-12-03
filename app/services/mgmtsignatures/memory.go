package mgmtsignatures

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"sync"

	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
)

// MemCatalog is an in-process Catalog for tests (Cloud/CGO-free).
type MemCatalog struct {
	mu             sync.Mutex
	byID           map[uuid.UUID]gen.Signature
	memberships    map[uuid.UUID][]gen.SignatureListMembership
	sources        map[uuid.UUID]gen.SignatureListSource
	sourceByModule map[string]uuid.UUID
	events         []gen.SignatureEvent
	cursors        map[string]gen.SignatureTailCursor
	// FailNextUpsert, when set, is returned once from InsertSignature (injected tx test).
	FailNextUpsert error
}

func NewMemCatalog() *MemCatalog {
	return &MemCatalog{
		byID:           make(map[uuid.UUID]gen.Signature),
		memberships:    make(map[uuid.UUID][]gen.SignatureListMembership),
		sources:        make(map[uuid.UUID]gen.SignatureListSource),
		sourceByModule: make(map[string]uuid.UUID),
		events:         []gen.SignatureEvent{},
		cursors:        make(map[string]gen.SignatureTailCursor),
	}
}

var _ Catalog = (*MemCatalog)(nil)

func (m *MemCatalog) GetSignatureByKindValue(_ context.Context, arg gen.GetSignatureByKindValueParams) (gen.Signature, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var tombstone *gen.Signature
	for _, row := range m.byID {
		if row.Kind == arg.Kind && row.Value == arg.Value {
			if !row.DeletedAt.Valid {
				return row, nil
			}
			cp := row
			tombstone = &cp
		}
	}
	if tombstone != nil {
		return *tombstone, nil
	}
	return gen.Signature{}, sql.ErrNoRows
}

func (m *MemCatalog) GetSignatureByID(_ context.Context, id uuid.UUID) (gen.Signature, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[id]
	if !ok {
		return gen.Signature{}, sql.ErrNoRows
	}
	return row, nil
}

func (m *MemCatalog) GetLiveSignature(_ context.Context, id uuid.UUID) (gen.GetLiveSignatureRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[id]
	if !ok || row.DeletedAt.Valid {
		return gen.GetLiveSignatureRow{}, sql.ErrNoRows
	}
	return liveRow(row, m.onList(id, "blacklist"), m.onList(id, "whitelist")), nil
}

func (m *MemCatalog) ListLiveSignatures(_ context.Context, arg gen.ListLiveSignaturesParams) ([]gen.ListLiveSignaturesRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var live []gen.Signature
	for _, row := range m.byID {
		if row.DeletedAt.Valid {
			continue
		}
		if arg.Kind.Valid && row.Kind != arg.Kind.String {
			continue
		}
		if arg.Verdict.Valid && row.Verdict != arg.Verdict.String {
			continue
		}
		if arg.Mode.Valid && row.Mode != arg.Mode.String {
			continue
		}
		if arg.Q.Valid && arg.Q.String != "" {
			if !strings.Contains(strings.ToLower(row.Value), strings.ToLower(arg.Q.String)) {
				continue
			}
		}
		if arg.LastSeenSite.Valid && row.LastSeenSite.String != arg.LastSeenSite.String {
			continue
		}
		if arg.Ja4A.Valid && row.Ja4A.String != arg.Ja4A.String {
			continue
		}
		if arg.Ja4B.Valid && row.Ja4B.String != arg.Ja4B.String {
			continue
		}
		if arg.Ja4C.Valid && row.Ja4C.String != arg.Ja4C.String {
			continue
		}
		onBlack := m.onList(row.ID, "blacklist")
		onWhite := m.onList(row.ID, "whitelist")
		if arg.OnBlacklist.Valid && onBlack != arg.OnBlacklist.Bool {
			continue
		}
		if arg.OnWhitelist.Valid && onWhite != arg.OnWhitelist.Bool {
			continue
		}
		if arg.CursorLastSeenAt.Valid {
			if row.LastSeenAt.After(arg.CursorLastSeenAt.Time) {
				continue
			}
			if row.LastSeenAt.Equal(arg.CursorLastSeenAt.Time) && bytesGreaterOrEqual(row.ID, arg.CursorID) {
				continue
			}
		}
		live = append(live, row)
	}
	sort.Slice(live, func(i, j int) bool {
		if !live[i].LastSeenAt.Equal(live[j].LastSeenAt) {
			return live[i].LastSeenAt.After(live[j].LastSeenAt)
		}
		return bytesGreater(live[i].ID, live[j].ID)
	})
	limit := arg.PageLimit
	if limit < 0 {
		limit = 0
	}
	if int(limit) < len(live) {
		live = live[:limit]
	}
	out := make([]gen.ListLiveSignaturesRow, 0, len(live))
	for _, row := range live {
		out = append(out, listRow(row, m.onList(row.ID, "blacklist"), m.onList(row.ID, "whitelist")))
	}
	return out, nil
}

func (m *MemCatalog) InsertSignature(_ context.Context, arg gen.InsertSignatureParams) (gen.Signature, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailNextUpsert != nil {
		err := m.FailNextUpsert
		m.FailNextUpsert = nil
		return gen.Signature{}, err
	}
	for _, row := range m.byID {
		if row.Kind == arg.Kind && row.Value == arg.Value && !row.DeletedAt.Valid {
			return gen.Signature{}, sql.ErrNoRows
		}
	}
	row := signatureFromInsert(arg)
	m.byID[row.ID] = row
	return row, nil
}

func (m *MemCatalog) PatchSignatureLabels(_ context.Context, arg gen.PatchSignatureLabelsParams) (gen.Signature, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[arg.ID]
	if !ok || row.DeletedAt.Valid {
		return gen.Signature{}, sql.ErrNoRows
	}
	if arg.Verdict.Valid {
		row.Verdict = arg.Verdict.String
	}
	if arg.Mode.Valid {
		row.Mode = arg.Mode.String
	}
	row.UpdatedAt = arg.UpdatedAt
	m.byID[arg.ID] = row
	return row, nil
}

func (m *MemCatalog) SoftDeleteSignature(_ context.Context, arg gen.SoftDeleteSignatureParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[arg.ID]
	if !ok || row.DeletedAt.Valid {
		return nil
	}
	row.DeletedAt = arg.DeletedAt
	row.UpdatedAt = arg.UpdatedAt
	m.byID[arg.ID] = row
	return nil
}

func (m *MemCatalog) RestoreSignature(_ context.Context, arg gen.RestoreSignatureParams) (gen.Signature, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[arg.ID]
	if !ok {
		return gen.Signature{}, sql.ErrNoRows
	}
	row.DeletedAt = sql.NullTime{}
	row.LastSeenAt = arg.LastSeenAt
	row.LastSeenSite = arg.LastSeenSite
	row.SeenCount++
	row.UpdatedAt = arg.UpdatedAt
	m.byID[arg.ID] = row
	return row, nil
}

func (m *MemCatalog) TouchSignatureSeen(_ context.Context, arg gen.TouchSignatureSeenParams) (gen.Signature, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[arg.ID]
	if !ok || row.DeletedAt.Valid {
		return gen.Signature{}, sql.ErrNoRows
	}
	row.LastSeenAt = arg.LastSeenAt
	row.LastSeenSite = arg.LastSeenSite
	row.SeenCount++
	row.UpdatedAt = arg.UpdatedAt
	m.byID[arg.ID] = row
	return row, nil
}

func (m *MemCatalog) ListSignatureMemberships(_ context.Context, signatureID uuid.UUID) ([]gen.SignatureListMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.memberships[signatureID]
	if out == nil {
		return []gen.SignatureListMembership{}, nil
	}
	return append([]gen.SignatureListMembership{}, out...), nil
}

func (m *MemCatalog) ListSignatureListSources(_ context.Context) ([]gen.SignatureListSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]gen.SignatureListSource, 0, len(m.sources))
	for _, row := range m.sources {
		if row.DeletedAt.Valid {
			continue
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModuleID < out[j].ModuleID })
	return out, nil
}

func (m *MemCatalog) GetSignatureListSource(_ context.Context, id uuid.UUID) (gen.SignatureListSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.sources[id]
	if !ok || row.DeletedAt.Valid {
		return gen.SignatureListSource{}, sql.ErrNoRows
	}
	return row, nil
}

func (m *MemCatalog) GetSignatureListSourceByModuleID(_ context.Context, moduleID string) (gen.SignatureListSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.sourceByModule[moduleID]
	if !ok {
		return gen.SignatureListSource{}, sql.ErrNoRows
	}
	row, ok := m.sources[id]
	if !ok {
		return gen.SignatureListSource{}, sql.ErrNoRows
	}
	return row, nil
}

func (m *MemCatalog) InsertSignatureListSource(_ context.Context, arg gen.InsertSignatureListSourceParams) (gen.SignatureListSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row := gen.SignatureListSource{
		ID:              arg.ID,
		ModuleID:        arg.ModuleID,
		Kind:            arg.Kind,
		Target:          arg.Target,
		Role:            arg.Role,
		SourceType:      arg.SourceType,
		Url:             arg.Url,
		Path:            arg.Path,
		Format:          arg.Format,
		CommentPrefix:   arg.CommentPrefix,
		Separator:       arg.Separator,
		RefreshInterval: arg.RefreshInterval,
		IfModifiedSince: arg.IfModifiedSince,
		License:         arg.License,
		LastRefreshAt:   arg.LastRefreshAt,
		LastError:       arg.LastError,
		CreatedAt:       arg.CreatedAt,
		UpdatedAt:       arg.UpdatedAt,
		DeletedAt:       arg.DeletedAt,
	}
	m.sources[row.ID] = row
	m.sourceByModule[row.ModuleID] = row.ID
	return row, nil
}

func (m *MemCatalog) UpdateSignatureListSource(_ context.Context, arg gen.UpdateSignatureListSourceParams) (gen.SignatureListSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.sourceByModule[arg.ModuleID]
	if !ok {
		return gen.SignatureListSource{}, sql.ErrNoRows
	}
	row := m.sources[id]
	row.Kind = arg.Kind
	row.Target = arg.Target
	row.Role = arg.Role
	row.SourceType = arg.SourceType
	row.Url = arg.Url
	row.Path = arg.Path
	row.Format = arg.Format
	row.CommentPrefix = arg.CommentPrefix
	row.Separator = arg.Separator
	row.RefreshInterval = arg.RefreshInterval
	row.IfModifiedSince = arg.IfModifiedSince
	row.License = arg.License
	row.UpdatedAt = arg.UpdatedAt
	row.DeletedAt = sql.NullTime{}
	m.sources[id] = row
	return row, nil
}

func (m *MemCatalog) TouchSignatureListSourceRefresh(_ context.Context, arg gen.TouchSignatureListSourceRefreshParams) (gen.SignatureListSource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.sources[arg.ID]
	if !ok || row.DeletedAt.Valid {
		return gen.SignatureListSource{}, sql.ErrNoRows
	}
	row.LastRefreshAt = arg.LastRefreshAt
	row.LastError = arg.LastError
	row.UpdatedAt = arg.UpdatedAt
	m.sources[arg.ID] = row
	return row, nil
}

func (m *MemCatalog) UpsertSignatureMembership(_ context.Context, arg gen.UpsertSignatureMembershipParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.memberships[arg.SignatureID]
	for i, mem := range list {
		if mem.SourceID == arg.SourceID {
			list[i].Role = arg.Role
			m.memberships[arg.SignatureID] = list
			return nil
		}
	}
	m.memberships[arg.SignatureID] = append(list, gen.SignatureListMembership{
		SignatureID: arg.SignatureID,
		SourceID:    arg.SourceID,
		Role:        arg.Role,
		CreatedAt:   arg.CreatedAt,
	})
	return nil
}

func (m *MemCatalog) ListBlockSetCandidates(_ context.Context) ([]gen.ListBlockSetCandidatesRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []gen.ListBlockSetCandidatesRow{}
	for _, row := range m.byID {
		if row.DeletedAt.Valid {
			continue
		}
		onBlack := m.onList(row.ID, "blacklist")
		onWhite := m.onList(row.ID, "whitelist")
		if row.Verdict != "bad" && len(m.memberships[row.ID]) == 0 {
			continue
		}
		out = append(out, gen.ListBlockSetCandidatesRow{
			Kind:        row.Kind,
			Value:       row.Value,
			Verdict:     row.Verdict,
			Origin:      row.Origin,
			LastSeenAt:  row.LastSeenAt,
			OnBlacklist: onBlack,
			OnWhitelist: onWhite,
		})
	}
	return out, nil
}

func (m *MemCatalog) InsertSignatureEvent(_ context.Context, arg gen.InsertSignatureEventParams) (gen.SignatureEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row := gen.SignatureEvent{
		ID:              arg.ID,
		SignatureID:     arg.SignatureID,
		Kind:            arg.Kind,
		Value:           arg.Value,
		Verdict:         arg.Verdict,
		PreviousVerdict: arg.PreviousVerdict,
		Origin:          arg.Origin,
		Site:            arg.Site,
		Path:            arg.Path,
		OccurredAt:      arg.OccurredAt,
		CreatedAt:       arg.CreatedAt,
		DeletedAt:       arg.DeletedAt,
	}
	m.events = append(m.events, row)
	return row, nil
}

func (m *MemCatalog) ListSignatureEvents(_ context.Context, arg gen.ListSignatureEventsParams) ([]gen.SignatureEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var live []gen.SignatureEvent
	for _, row := range m.events {
		if row.SignatureID != arg.SignatureID || row.DeletedAt.Valid {
			continue
		}
		if arg.CursorOccurredAt.Valid {
			if row.OccurredAt.After(arg.CursorOccurredAt.Time) {
				continue
			}
			if row.OccurredAt.Equal(arg.CursorOccurredAt.Time) && bytesGreaterOrEqual(row.ID, arg.CursorID) {
				continue
			}
		}
		live = append(live, row)
	}
	sort.Slice(live, func(i, j int) bool {
		if !live[i].OccurredAt.Equal(live[j].OccurredAt) {
			return live[i].OccurredAt.After(live[j].OccurredAt)
		}
		return bytesGreater(live[i].ID, live[j].ID)
	})
	limit := arg.PageLimit
	if limit < 0 {
		limit = 0
	}
	if int(limit) < len(live) {
		live = live[:limit]
	}
	if live == nil {
		return []gen.SignatureEvent{}, nil
	}
	return live, nil
}

func (m *MemCatalog) StampSignatureOrigin(_ context.Context, arg gen.StampSignatureOriginParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[arg.ID]
	if !ok || row.DeletedAt.Valid {
		return nil
	}
	row.Origin = arg.Origin
	row.UpdatedAt = arg.UpdatedAt
	m.byID[arg.ID] = row
	return nil
}

func (m *MemCatalog) SetSignatureVerdictBad(_ context.Context, arg gen.SetSignatureVerdictBadParams) (gen.Signature, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.byID[arg.ID]
	if !ok || row.DeletedAt.Valid {
		return gen.Signature{}, sql.ErrNoRows
	}
	row.Verdict = verdictBad
	row.UpdatedAt = arg.UpdatedAt
	m.byID[arg.ID] = row
	return row, nil
}

func (m *MemCatalog) GetSignatureTailCursor(_ context.Context, site string) (gen.SignatureTailCursor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.cursors[site]
	if !ok {
		return gen.SignatureTailCursor{}, sql.ErrNoRows
	}
	return row, nil
}

func (m *MemCatalog) ListSignatureTailCursors(_ context.Context) ([]gen.SignatureTailCursor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]gen.SignatureTailCursor, 0, len(m.cursors))
	for _, row := range m.cursors {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Site < out[j].Site })
	return out, nil
}

func (m *MemCatalog) UpsertSignatureTailCursor(_ context.Context, arg gen.UpsertSignatureTailCursorParams) (gen.SignatureTailCursor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row := gen.SignatureTailCursor{
		Site:       arg.Site,
		Inode:      arg.Inode,
		ByteOffset: arg.ByteOffset,
		LastLineAt: arg.LastLineAt,
		UpdatedAt:  arg.UpdatedAt,
	}
	m.cursors[arg.Site] = row
	return row, nil
}

func (m *MemCatalog) SoftDeleteAgedGoodSignatures(_ context.Context, arg gen.SoftDeleteAgedGoodSignaturesParams) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for id, row := range m.byID {
		if row.DeletedAt.Valid {
			continue
		}
		if row.Verdict != verdictGood {
			continue
		}
		if row.Origin != originIngest && row.Origin != originHoneypot {
			continue
		}
		if !row.LastSeenAt.Before(arg.Before) {
			continue
		}
		if len(m.memberships[id]) > 0 {
			continue
		}
		row.DeletedAt = arg.DeletedAt
		row.UpdatedAt = arg.UpdatedAt
		m.byID[id] = row
		n++
	}
	return n, nil
}

func (m *MemCatalog) SoftDeleteAgedHoneypotOverflow(_ context.Context, arg gen.SoftDeleteAgedHoneypotOverflowParams) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var live []gen.Signature
	for _, row := range m.byID {
		if row.DeletedAt.Valid || row.Origin != originHoneypot || row.Kind != arg.Kind {
			continue
		}
		live = append(live, row)
	}
	sort.Slice(live, func(i, j int) bool {
		if !live[i].LastSeenAt.Equal(live[j].LastSeenAt) {
			return live[i].LastSeenAt.After(live[j].LastSeenAt)
		}
		return bytesGreater(live[i].ID, live[j].ID)
	})
	capN := int(arg.KindCap)
	if capN < 0 {
		capN = 0
	}
	if len(live) <= capN {
		return 0, nil
	}
	overflow := live[capN:]
	for _, row := range overflow {
		row.DeletedAt = arg.DeletedAt
		row.UpdatedAt = arg.UpdatedAt
		m.byID[row.ID] = row
	}
	return int64(len(overflow)), nil
}

func (m *MemCatalog) SoftDeleteAgedSignatureEvents(_ context.Context, arg gen.SoftDeleteAgedSignatureEventsParams) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for i, row := range m.events {
		if row.DeletedAt.Valid {
			continue
		}
		if !row.OccurredAt.Before(arg.Before) {
			continue
		}
		row.DeletedAt = arg.DeletedAt
		m.events[i] = row
		n++
	}
	return n, nil
}

func (m *MemCatalog) InTx(_ context.Context, fn func(Catalog) error) error {
	m.mu.Lock()
	snapID := make(map[uuid.UUID]gen.Signature, len(m.byID))
	for k, v := range m.byID {
		snapID[k] = v
	}
	snapCur := make(map[string]gen.SignatureTailCursor, len(m.cursors))
	for k, v := range m.cursors {
		snapCur[k] = v
	}
	snapEvents := append([]gen.SignatureEvent{}, m.events...)
	snapMem := make(map[uuid.UUID][]gen.SignatureListMembership, len(m.memberships))
	for k, v := range m.memberships {
		snapMem[k] = append([]gen.SignatureListMembership{}, v...)
	}
	fail := m.FailNextUpsert
	m.mu.Unlock()

	err := fn(m)
	if err != nil {
		m.mu.Lock()
		m.byID = snapID
		m.cursors = snapCur
		m.events = snapEvents
		m.memberships = snapMem
		m.FailNextUpsert = fail
		m.mu.Unlock()
	}
	return err
}

func (m *MemCatalog) onList(id uuid.UUID, role string) bool {
	for _, mem := range m.memberships[id] {
		if mem.Role == role {
			return true
		}
	}
	return false
}

func bytesGreater(a, b uuid.UUID) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func bytesGreaterOrEqual(a, b uuid.UUID) bool {
	return a == b || bytesGreater(a, b)
}

func signatureFromInsert(arg gen.InsertSignatureParams) gen.Signature {
	return gen.Signature{
		ID:                  arg.ID,
		Kind:                arg.Kind,
		Value:               arg.Value,
		ClientValue:         arg.ClientValue,
		Verdict:             arg.Verdict,
		Mode:                arg.Mode,
		Origin:              arg.Origin,
		FirstSeenAt:         arg.FirstSeenAt,
		LastSeenAt:          arg.LastSeenAt,
		LastSeenSite:        arg.LastSeenSite,
		SeenCount:           arg.SeenCount,
		Ja4A:                arg.Ja4A,
		Ja4B:                arg.Ja4B,
		Ja4C:                arg.Ja4C,
		Ja4Overridden:       arg.Ja4Overridden,
		Ja4OverrideHeader:   arg.Ja4OverrideHeader,
		Ja4KnownApplication: arg.Ja4KnownApplication,
		Ja4KnownLibrary:     arg.Ja4KnownLibrary,
		GeoCountry:          arg.GeoCountry,
		GeoSubdivision:      arg.GeoSubdivision,
		GeoCity:             arg.GeoCity,
		GeoLat:              arg.GeoLat,
		GeoLon:              arg.GeoLon,
		GeoAccuracyKm:       arg.GeoAccuracyKm,
		Asn:                 arg.Asn,
		AsOrg:               arg.AsOrg,
		UaFamily:            arg.UaFamily,
		UaMajor:             arg.UaMajor,
		UaOsFamily:          arg.UaOsFamily,
		UaDeviceFamily:      arg.UaDeviceFamily,
		UaIsBotToken:        arg.UaIsBotToken,
		CreatedAt:           arg.CreatedAt,
		UpdatedAt:           arg.UpdatedAt,
		DeletedAt:           arg.DeletedAt,
	}
}

func liveRow(row gen.Signature, onBlack, onWhite bool) gen.GetLiveSignatureRow {
	return gen.GetLiveSignatureRow{
		ID:                  row.ID,
		Kind:                row.Kind,
		Value:               row.Value,
		ClientValue:         row.ClientValue,
		Verdict:             row.Verdict,
		Mode:                row.Mode,
		Origin:              row.Origin,
		FirstSeenAt:         row.FirstSeenAt,
		LastSeenAt:          row.LastSeenAt,
		LastSeenSite:        row.LastSeenSite,
		SeenCount:           row.SeenCount,
		Ja4A:                row.Ja4A,
		Ja4B:                row.Ja4B,
		Ja4C:                row.Ja4C,
		Ja4Overridden:       row.Ja4Overridden,
		Ja4OverrideHeader:   row.Ja4OverrideHeader,
		Ja4KnownApplication: row.Ja4KnownApplication,
		Ja4KnownLibrary:     row.Ja4KnownLibrary,
		GeoCountry:          row.GeoCountry,
		GeoSubdivision:      row.GeoSubdivision,
		GeoCity:             row.GeoCity,
		GeoLat:              row.GeoLat,
		GeoLon:              row.GeoLon,
		GeoAccuracyKm:       row.GeoAccuracyKm,
		Asn:                 row.Asn,
		AsOrg:               row.AsOrg,
		UaFamily:            row.UaFamily,
		UaMajor:             row.UaMajor,
		UaOsFamily:          row.UaOsFamily,
		UaDeviceFamily:      row.UaDeviceFamily,
		UaIsBotToken:        row.UaIsBotToken,
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
		DeletedAt:           row.DeletedAt,
		OnBlacklist:         onBlack,
		OnWhitelist:         onWhite,
	}
}

func listRow(row gen.Signature, onBlack, onWhite bool) gen.ListLiveSignaturesRow {
	lr := liveRow(row, onBlack, onWhite)
	return gen.ListLiveSignaturesRow{
		ID:                  lr.ID,
		Kind:                lr.Kind,
		Value:               lr.Value,
		ClientValue:         lr.ClientValue,
		Verdict:             lr.Verdict,
		Mode:                lr.Mode,
		Origin:              lr.Origin,
		FirstSeenAt:         lr.FirstSeenAt,
		LastSeenAt:          lr.LastSeenAt,
		LastSeenSite:        lr.LastSeenSite,
		SeenCount:           lr.SeenCount,
		Ja4A:                lr.Ja4A,
		Ja4B:                lr.Ja4B,
		Ja4C:                lr.Ja4C,
		Ja4Overridden:       lr.Ja4Overridden,
		Ja4OverrideHeader:   lr.Ja4OverrideHeader,
		Ja4KnownApplication: lr.Ja4KnownApplication,
		Ja4KnownLibrary:     lr.Ja4KnownLibrary,
		GeoCountry:          lr.GeoCountry,
		GeoSubdivision:      lr.GeoSubdivision,
		GeoCity:             lr.GeoCity,
		GeoLat:              lr.GeoLat,
		GeoLon:              lr.GeoLon,
		GeoAccuracyKm:       lr.GeoAccuracyKm,
		Asn:                 lr.Asn,
		AsOrg:               lr.AsOrg,
		UaFamily:            lr.UaFamily,
		UaMajor:             lr.UaMajor,
		UaOsFamily:          lr.UaOsFamily,
		UaDeviceFamily:      lr.UaDeviceFamily,
		UaIsBotToken:        lr.UaIsBotToken,
		CreatedAt:           lr.CreatedAt,
		UpdatedAt:           lr.UpdatedAt,
		DeletedAt:           lr.DeletedAt,
		OnBlacklist:         lr.OnBlacklist,
		OnWhitelist:         lr.OnWhitelist,
	}
}
