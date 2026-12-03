package mgmtsignatures

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const eventCursorPrefix = "sev1."

type eventCursor struct {
	OccurredAt time.Time
	ID         uuid.UUID
}

func encodeEventCursor(occurredAt time.Time, id uuid.UUID) string {
	payload := occurredAt.UTC().Format(time.RFC3339Nano) + "\x00" + id.String()
	return eventCursorPrefix + base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func decodeEventCursor(cursor string) (eventCursor, error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" || !strings.HasPrefix(cursor, eventCursorPrefix) {
		return eventCursor{}, ErrInvalidCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(cursor, eventCursorPrefix))
	if err != nil {
		return eventCursor{}, fmt.Errorf("%w: encoding", ErrInvalidCursor)
	}
	parts := strings.SplitN(string(raw), "\x00", 2)
	if len(parts) != 2 {
		return eventCursor{}, ErrInvalidCursor
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return eventCursor{}, fmt.Errorf("%w: timestamp", ErrInvalidCursor)
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return eventCursor{}, fmt.Errorf("%w: id", ErrInvalidCursor)
	}
	return eventCursor{OccurredAt: ts.UTC(), ID: id}, nil
}

func (s *Service) appendEvent(ctx context.Context, cat Catalog, row gen.Signature, origin, previous string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	now := s.clock()
	prev := sql.NullString{}
	if previous != "" {
		prev = sql.NullString{String: previous, Valid: true}
	}
	_, err = cat.InsertSignatureEvent(ctx, gen.InsertSignatureEventParams{
		ID:              id,
		SignatureID:     row.ID,
		Kind:            row.Kind,
		Value:           row.Value,
		Verdict:         row.Verdict,
		PreviousVerdict: prev,
		Origin:          origin,
		OccurredAt:      now,
		CreatedAt:       now,
	})
	return err
}

// ListEvents returns a keyset page of live signature_events (deleted_at IS NULL).
func (s *Service) ListEvents(ctx context.Context, id uuid.UUID, params api.ListMgmtSignatureEventsParams) (api.MgmtSignatureEventList, error) {
	limit := clampLimit(params.Limit)
	out := api.MgmtSignatureEventList{Data: []api.MgmtSignatureEvent{}, Limit: limit, NextCursor: nil}
	cat := s.catalog()
	if cat == nil {
		return api.MgmtSignatureEventList{}, ErrNotFound
	}
	if _, err := cat.GetLiveSignature(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return api.MgmtSignatureEventList{}, ErrNotFound
		}
		return api.MgmtSignatureEventList{}, err
	}
	arg := gen.ListSignatureEventsParams{SignatureID: id, PageLimit: limit + 1}
	if params.Cursor != nil && strings.TrimSpace(string(*params.Cursor)) != "" {
		cur, err := decodeEventCursor(string(*params.Cursor))
		if err != nil {
			return api.MgmtSignatureEventList{}, ErrInvalidCursor
		}
		arg.CursorOccurredAt = sql.NullTime{Time: cur.OccurredAt, Valid: true}
		arg.CursorID = cur.ID
	}
	rows, err := cat.ListSignatureEvents(ctx, arg)
	if err != nil {
		return api.MgmtSignatureEventList{}, err
	}
	if int32(len(rows)) > limit {
		last := rows[limit-1]
		c := encodeEventCursor(last.OccurredAt, last.ID)
		out.NextCursor = &c
		rows = rows[:limit]
	}
	out.Data = make([]api.MgmtSignatureEvent, 0, len(rows))
	for _, row := range rows {
		out.Data = append(out.Data, toEvent(row))
	}
	return out, nil
}

func toEvent(row gen.SignatureEvent) api.MgmtSignatureEvent {
	return api.MgmtSignatureEvent{
		CreatedAt:       row.CreatedAt.UTC(),
		Id:              openapi_types.UUID(row.ID),
		Kind:            api.MgmtSignatureKind(row.Kind),
		OccurredAt:      row.OccurredAt.UTC(),
		Origin:          api.MgmtSignatureOrigin(row.Origin),
		Path:            nullStr(row.Path),
		PreviousVerdict: nullStr(row.PreviousVerdict),
		SignatureId:     openapi_types.UUID(row.SignatureID),
		Site:            nullStr(row.Site),
		Value:           row.Value,
		Verdict:         api.MgmtSignatureVerdict(row.Verdict),
	}
}
