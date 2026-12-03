package logs

import (
	"context"
	"database/sql"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/3a9f6a8896/kcaddy2/app/workers"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// NewDBService returns an admin logs Service backed by PostgreSQL.
// n may be nil — WS broadcasts are skipped if no notifier is provided.
// Events are append-only (P5: no Update/Delete queries on events table).
func NewDBService(db *store.DB, n port.Notifier) *Service {
	return &Service{db: db, notifier: n}
}

func (s *Service) dbListEvents(params api.ListEventsParams) api.EventList {
	ctx := context.Background()
	limit := normalizeLimit(params.Limit)
	if err := cursorDecodeError(params.Cursor); err != nil {
		return api.EventList{Data: []api.Event{}, NextCursor: nil}
	}
	cursorAt, cursorID, _ := cursorSQLArgs(params.Cursor)
	actorIDs := apiUUIDsToGen(params.ActorUserId)
	rows, err := s.db.Q().ListEventsPage(ctx, gen.ListEventsPageParams{
		CursorOccurredAt: sql.NullString{String: store.FormatTimestamp(derefTime(cursorAt)), Valid: cursorAt != nil},
		CursorID:         derefUUID(cursorID),
		Filter:           filterNullString(params.Filter),
		ActorUserIds:     actorIDs,
		PageLimit:        pageLimitPlusOne(limit),
	})
	if err != nil {
		return api.EventList{Data: []api.Event{}, NextCursor: nil}
	}
	items := make([]api.Event, 0, len(rows))
	for _, r := range rows {
		items = append(items, listEventsPageRowToAPI(r, false))
	}
	next, page := nextCursorFromPage(items, limit, func(e api.Event) time.Time { return e.OccurredAt }, func(e api.Event) uuid.UUID {
		return uuid.UUID(e.Id)
	})
	return api.EventList{Data: page, NextCursor: next}
}

func (s *Service) dbGetEvent(eventID openapi_types.UUID) (api.Event, error) {
	ctx := context.Background()
	row, err := s.db.Q().GetEvent(ctx, uuid.UUID(eventID))
	if err != nil {
		return api.Event{}, ErrEventNotFound
	}
	return getEventRowToAPI(row), nil
}

func (s *Service) dbListWeblogs(params api.ListWeblogsParams) api.WeblogList {
	ctx := context.Background()
	limit := normalizeLimit(params.Limit)
	if err := cursorDecodeError(params.Cursor); err != nil {
		return api.WeblogList{Data: []api.Weblog{}, NextCursor: nil}
	}
	cursorAt, cursorID, _ := cursorSQLArgs(params.Cursor)
	actorIDs := apiUUIDsToGen(params.ActorUserId)
	rows, err := s.db.Q().ListWeblogsPage(ctx, gen.ListWeblogsPageParams{
		CursorOccurredAt: sql.NullString{String: store.FormatTimestamp(derefTime(cursorAt)), Valid: cursorAt != nil},
		CursorID:         derefUUID(cursorID),
		Filter:           filterNullString(params.Filter),
		ActorUserIds:     actorIDs,
		PageLimit:        pageLimitPlusOne(limit),
	})
	if err != nil {
		return api.WeblogList{Data: []api.Weblog{}, NextCursor: nil}
	}
	items := make([]api.Weblog, 0, len(rows))
	for _, r := range rows {
		items = append(items, listWeblogsPageRowToAPI(r, false))
	}
	next, page := nextCursorFromPage(items, limit, func(w api.Weblog) time.Time { return w.OccurredAt }, func(w api.Weblog) uuid.UUID {
		return uuid.UUID(w.Id)
	})
	return api.WeblogList{Data: page, NextCursor: next}
}

func (s *Service) dbGetWeblog(weblogID openapi_types.UUID) (api.Weblog, error) {
	ctx := context.Background()
	row, err := s.db.Q().GetWeblog(ctx, uuid.UUID(weblogID))
	if err != nil {
		return api.Weblog{}, ErrWeblogNotFound
	}
	return getWeblogRowToAPI(row), nil
}

func (s *Service) dbDeleteWeblog(weblogID openapi_types.UUID) error {
	ctx := context.Background()
	if err := s.db.Q().SoftDeleteWeblog(ctx, gen.SoftDeleteWeblogParams{
		ID:        uuid.UUID(weblogID),
		DeletedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true},
	}); err != nil {
		return err
	}
	if s.notifier != nil {
		s.notifier.BroadcastRowRemove("weblogs", weblogID.String())
	}
	return nil
}

func (s *Service) dbDeleteEvent(eventID openapi_types.UUID, deletedBy uuid.NullUUID) error {
	ctx := context.Background()
	if _, err := s.db.Q().GetEvent(ctx, uuid.UUID(eventID)); err != nil {
		return ErrEventNotFound
	}
	if err := s.db.Q().InsertEventSuppression(ctx, gen.InsertEventSuppressionParams{
		EventID:   uuid.UUID(eventID),
		DeletedBy: deletedBy,
		DeletedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}
	if s.notifier != nil {
		s.notifier.BroadcastRowRemove("events", eventID.String())
	}
	return nil
}

func (s *Service) dbDeleteEvents(req api.BulkIdRequest, deletedBy uuid.NullUUID) api.BulkDeleteResult {
	ctx := context.Background()
	ids := make([]uuid.UUID, 0, len(req.Ids))
	for _, id := range req.Ids {
		ids = append(ids, uuid.UUID(id))
	}
	_ = s.db.Q().InsertEventSuppressions(ctx, gen.InsertEventSuppressionsParams{
		IdsJson:   []byte(store.UUIDsToJSON(ids)),
		DeletedBy: deletedBy,
		DeletedAt: time.Now().UTC(),
	})
	for _, id := range req.Ids {
		if s.notifier != nil {
			s.notifier.BroadcastRowRemove("events", id.String())
		}
	}
	return api.BulkDeleteResult{DeletedCount: int32(len(ids))}
}

func (s *Service) dbDeleteWeblogs(req api.BulkIdRequest) api.BulkDeleteResult {
	ctx := context.Background()
	ids := make([]uuid.UUID, 0, len(req.Ids))
	for _, id := range req.Ids {
		ids = append(ids, uuid.UUID(id))
	}
	_ = s.db.Q().SoftDeleteWeblogs(ctx, gen.SoftDeleteWeblogsParams{
		IdsJson:   []byte(store.UUIDsToJSON(ids)),
		DeletedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true},
	})
	for _, id := range req.Ids {
		if s.notifier != nil {
			s.notifier.BroadcastRowRemove("weblogs", id.String())
		}
	}
	return api.BulkDeleteResult{DeletedCount: int32(len(ids))}
}

func (s *Service) dbListWebhooks() api.WebhookList {
	ctx := context.Background()
	rows, err := s.db.Q().ListWebhooks(ctx)
	if err != nil {
		return api.WebhookList{Data: []api.Webhook{}, NextCursor: nil}
	}
	items := make([]api.Webhook, 0, len(rows))
	for _, r := range rows {
		items = append(items, listWebhookRowToAPI(r))
	}
	return api.WebhookList{Data: items, NextCursor: nil}
}

func (s *Service) dbCreateWebhook(ctx context.Context, req api.WebhookCreate) api.Webhook {
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	whID, _ := uuid.NewV7()
	whNow := time.Now().UTC()
	row, err := s.db.Q().CreateWebhook(ctx, gen.CreateWebhookParams{
		ID:            whID,
		EventCategory: string(req.EventCategory),
		TargetUrl:     req.TargetUrl,
		Active:        stypes.BoolInt(active),
		SecretKey:     sql.NullString{},
		CreatedAt:     whNow,
		UpdatedAt:     whNow,
	})
	if err != nil {
		return api.Webhook{Id: newUUID(), EventCategory: req.EventCategory, TargetUrl: req.TargetUrl, Active: active}
	}
	audit.AdminWebhookCreate(ctx, string(req.EventCategory), req.TargetUrl)
	return createWebhookRowToAPI(row)
}

func (s *Service) dbGetWebhook(webhookID openapi_types.UUID) (api.Webhook, error) {
	ctx := context.Background()
	row, err := s.db.Q().GetWebhook(ctx, uuid.UUID(webhookID))
	if err != nil {
		return api.Webhook{}, ErrWebhookNotFound
	}
	return getWebhookRowToAPI(row), nil
}

func (s *Service) dbUpdateWebhook(ctx context.Context, webhookID openapi_types.UUID, req api.WebhookUpdate) (api.Webhook, error) {
	id := uuid.UUID(webhookID)

	// Fetch current to merge unchanged non-null fields.
	current, err := s.db.Q().GetWebhook(ctx, id)
	if err != nil {
		return api.Webhook{}, ErrWebhookNotFound
	}

	newCategory := current.EventCategory
	if req.EventCategory != nil {
		newCategory = string(*req.EventCategory)
	}
	newTargetURL := current.TargetUrl
	if req.TargetUrl != nil {
		newTargetURL = *req.TargetUrl
	}
	newActive := current.Active
	if req.Active != nil {
		newActive = stypes.BoolInt(*req.Active)
	}

	row, err := s.db.Q().UpdateWebhook(ctx, gen.UpdateWebhookParams{
		ID:            id,
		EventCategory: newCategory,
		TargetUrl:     newTargetURL,
		Active:        newActive,
		UpdatedAt:     time.Now().UTC(),
	})
	if err != nil {
		return api.Webhook{}, ErrWebhookNotFound
	}
	audit.AdminWebhookUpdate(ctx, webhookID.String(), newCategory, newTargetURL, bool(newActive))
	return updateWebhookRowToAPI(row), nil
}

func (s *Service) dbDeleteWebhook(ctx context.Context, webhookID openapi_types.UUID) error {
	audit.AdminWebhookDelete(ctx, webhookID.String())
	return s.db.Q().SoftDeleteWebhook(ctx, gen.SoftDeleteWebhookParams{
		ID:        uuid.UUID(webhookID),
		DeletedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true},
	})
}

func (s *Service) dbTestWebhook(webhookID openapi_types.UUID) (api.WebhookTestResult, error) {
	ctx := context.Background()
	row, err := s.db.Q().GetWebhook(ctx, uuid.UUID(webhookID))
	if err != nil {
		return api.WebhookTestResult{}, ErrWebhookNotFound
	}
	opID := uuid.NewString()
	if err := workers.EnqueueWebhookDelivery(ctx, opID, row.TargetUrl); err != nil {
		return api.WebhookTestResult{}, err
	}
	excerpt := "delivery queued"
	return api.WebhookTestResult{
		Delivered:       true,
		StatusCode:      int32(202),
		ResponseExcerpt: &excerpt,
	}, nil
}

// Webhook row converters.

func listWebhookRowToAPI(r gen.ListWebhooksRow) api.Webhook {
	return api.Webhook{
		Id:            openapi_types.UUID(r.ID),
		EventCategory: api.LogEventCategory(r.EventCategory),
		TargetUrl:     r.TargetUrl,
		Active:        bool(r.Active),
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func createWebhookRowToAPI(r gen.CreateWebhookRow) api.Webhook {
	return api.Webhook{
		Id:            openapi_types.UUID(r.ID),
		EventCategory: api.LogEventCategory(r.EventCategory),
		TargetUrl:     r.TargetUrl,
		Active:        bool(r.Active),
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func getWebhookRowToAPI(r gen.GetWebhookRow) api.Webhook {
	return api.Webhook{
		Id:            openapi_types.UUID(r.ID),
		EventCategory: api.LogEventCategory(r.EventCategory),
		TargetUrl:     r.TargetUrl,
		Active:        bool(r.Active),
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func updateWebhookRowToAPI(r gen.UpdateWebhookRow) api.Webhook {
	return api.Webhook{
		Id:            openapi_types.UUID(r.ID),
		EventCategory: api.LogEventCategory(r.EventCategory),
		TargetUrl:     r.TargetUrl,
		Active:        bool(r.Active),
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func (s *Service) dbGetBadgeCounts(userID openapi_types.UUID) api.BadgeCounts {
	ctx := context.Background()
	uid := uuid.UUID(userID)

	eventsTotal, _ := s.db.Q().CountEventsTotal(ctx)
	weblogsTotal, _ := s.db.Q().CountWeblogsTotal(ctx)
	webhooksTotal, _ := s.db.Q().CountWebhooksActive(ctx)

	var eventsUnseen, weblogsUnseen int32
	if seenAt, err := s.db.Q().GetTabSeen(ctx, gen.GetTabSeenParams{UserID: uid, Topic: "events"}); err == nil {
		eventsUnseen, _ = s.db.Q().CountEventsSince(ctx, seenAt)
	}
	if seenAt, err := s.db.Q().GetTabSeen(ctx, gen.GetTabSeenParams{UserID: uid, Topic: "weblogs"}); err == nil {
		weblogsUnseen, _ = s.db.Q().CountWeblogsSince(ctx, seenAt)
	}

	return api.BadgeCounts{
		EventsTotal:   eventsTotal,
		EventsUnseen:  eventsUnseen,
		WeblogsTotal:  weblogsTotal,
		WeblogsUnseen: weblogsUnseen,
		WebhooksTotal: webhooksTotal,
	}
}

func (s *Service) dbMarkTabSeen(userID openapi_types.UUID, topic string) error {
	ctx := context.Background()
	return s.db.Q().UpsertTabSeen(ctx, gen.UpsertTabSeenParams{
		UserID: uuid.UUID(userID),
		Topic:  topic,
		SeenAt: time.Now().UTC(),
	})
}

func apiUUIDsToGen(ids *api.ActorUserIds) string {
	out := make([]uuid.UUID, 0)
	if ids != nil {
		for _, id := range *ids {
			out = append(out, uuid.UUID(id))
		}
	}
	return store.UUIDsToJSON(out)
}
