package mgmtsignatures

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const (
	defaultLimit int32 = 100
	maxLimit     int32 = 500
)

func clampLimit(limit *api.MgmtSignatureLimit) int32 {
	if limit == nil || *limit <= 0 {
		return defaultLimit
	}
	if *limit > maxLimit {
		return maxLimit
	}
	return *limit
}

func nullStr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.String
	return &s
}

func nullTime(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time.UTC()
	return &t
}

func nullF64(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	v := n.Float64
	return &v
}

func nullI32(n sql.NullInt32) *int32 {
	if !n.Valid {
		return nil
	}
	v := n.Int32
	return &v
}

func toListItem(row gen.ListLiveSignaturesRow) api.MgmtSignature {
	return api.MgmtSignature{
		ClientValue:   nullStr(row.ClientValue),
		FirstSeenAt:   row.FirstSeenAt.UTC(),
		Id:            openapi_types.UUID(row.ID),
		Ja4A:          nullStr(row.Ja4A),
		Ja4B:          nullStr(row.Ja4B),
		Ja4C:          nullStr(row.Ja4C),
		Ja4Overridden: row.Ja4Overridden,
		Kind:          api.MgmtSignatureKind(row.Kind),
		LastSeenAt:    row.LastSeenAt.UTC(),
		LastSeenSite:  nullStr(row.LastSeenSite),
		Mode:          api.MgmtSignatureMode(row.Mode),
		OnBlacklist:   row.OnBlacklist,
		OnWhitelist:   row.OnWhitelist,
		Origin:        api.MgmtSignatureOrigin(row.Origin),
		SeenCount:     row.SeenCount,
		Value:         row.Value,
		Verdict:       api.MgmtSignatureVerdict(row.Verdict),
	}
}

func detailFromLive(row gen.GetLiveSignatureRow, memberships []api.MgmtSignatureMembership) api.MgmtSignatureDetail {
	created := row.CreatedAt.UTC()
	updated := row.UpdatedAt.UTC()
	if memberships == nil {
		memberships = []api.MgmtSignatureMembership{}
	}
	return api.MgmtSignatureDetail{
		AsOrg:               nullStr(row.AsOrg),
		Asn:                 nullI32(row.Asn),
		ClientValue:         nullStr(row.ClientValue),
		CreatedAt:           &created,
		DeletedAt:           nullTime(row.DeletedAt),
		FirstSeenAt:         row.FirstSeenAt.UTC(),
		GeoAccuracyKm:       nullF64(row.GeoAccuracyKm),
		GeoCity:             nullStr(row.GeoCity),
		GeoCountry:          nullStr(row.GeoCountry),
		GeoLat:              nullF64(row.GeoLat),
		GeoLon:              nullF64(row.GeoLon),
		GeoSubdivision:      nullStr(row.GeoSubdivision),
		Id:                  openapi_types.UUID(row.ID),
		Ja4A:                nullStr(row.Ja4A),
		Ja4B:                nullStr(row.Ja4B),
		Ja4C:                nullStr(row.Ja4C),
		Ja4KnownApplication: nullStr(row.Ja4KnownApplication),
		Ja4KnownLibrary:     nullStr(row.Ja4KnownLibrary),
		Ja4Overridden:       row.Ja4Overridden,
		Ja4OverrideHeader:   nullStr(row.Ja4OverrideHeader),
		Kind:                api.MgmtSignatureKind(row.Kind),
		LastSeenAt:          row.LastSeenAt.UTC(),
		LastSeenSite:        nullStr(row.LastSeenSite),
		Memberships:         memberships,
		Mode:                api.MgmtSignatureMode(row.Mode),
		OnBlacklist:         row.OnBlacklist,
		OnWhitelist:         row.OnWhitelist,
		Origin:              api.MgmtSignatureOrigin(row.Origin),
		SeenCount:           row.SeenCount,
		UaDeviceFamily:      nullStr(row.UaDeviceFamily),
		UaFamily:            nullStr(row.UaFamily),
		UaIsBotToken:        row.UaIsBotToken,
		UaMajor:             nullStr(row.UaMajor),
		UaOsFamily:          nullStr(row.UaOsFamily),
		UpdatedAt:           &updated,
		Value:               row.Value,
		Verdict:             api.MgmtSignatureVerdict(row.Verdict),
	}
}

func (s *Service) toDetail(ctx context.Context, id uuid.UUID) (api.MgmtSignatureDetail, error) {
	row, err := s.cat.GetLiveSignature(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.MgmtSignatureDetail{}, ErrNotFound
		}
		return api.MgmtSignatureDetail{}, err
	}
	mems, err := s.cat.ListSignatureMemberships(ctx, id)
	if err != nil {
		return api.MgmtSignatureDetail{}, err
	}
	out := make([]api.MgmtSignatureMembership, 0, len(mems))
	for _, m := range mems {
		out = append(out, api.MgmtSignatureMembership{
			CreatedAt: m.CreatedAt.UTC(),
			Role:      api.MgmtSignatureListRole(m.Role),
			SourceId:  openapi_types.UUID(m.SourceID),
		})
	}
	return detailFromLive(row, out), nil
}

func nullString(s string) sql.NullString {
	s = strings.TrimSpace(s)
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func optEnum[T ~string](v *T) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: string(*v), Valid: true}
}

func toSource(row gen.SignatureListSource) api.MgmtSignatureSource {
	created := row.CreatedAt.UTC()
	updated := row.UpdatedAt.UTC()
	return api.MgmtSignatureSource{
		CommentPrefix:   nullStr(row.CommentPrefix),
		CreatedAt:       &created,
		DeletedAt:       nullTime(row.DeletedAt),
		Format:          nullStr(row.Format),
		Id:              openapi_types.UUID(row.ID),
		IfModifiedSince: row.IfModifiedSince,
		Kind:            api.MgmtSignatureListKind(row.Kind),
		LastError:       nullStr(row.LastError),
		LastRefreshAt:   nullTime(row.LastRefreshAt),
		License:         nullStr(row.License),
		ModuleId:        row.ModuleID,
		Path:            nullStr(row.Path),
		RefreshInterval: nullStr(row.RefreshInterval),
		Role:            api.MgmtSignatureListRole(row.Role),
		Separator:       nullStr(row.Separator),
		SourceType:      api.MgmtSignatureSourceType(row.SourceType),
		Target:          api.MgmtSignatureListTarget(row.Target),
		UpdatedAt:       &updated,
		Url:             nullStr(row.Url),
	}
}
