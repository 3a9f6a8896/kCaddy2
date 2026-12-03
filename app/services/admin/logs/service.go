package logs

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

var (
	ErrEventNotFound   = errors.New("event not found")
	ErrWeblogNotFound  = errors.New("weblog not found")
	ErrWebhookNotFound = errors.New("webhook not found")
)

type Service struct {
	db       *store.DB     // nil = memory mode
	notifier port.Notifier // nil = no WS broadcasts

	// memory-mode fields
	mu       sync.RWMutex
	events   map[openapi_types.UUID]*eventRecord
	weblogs  map[openapi_types.UUID]*weblogRecord
	webhooks map[openapi_types.UUID]*webhookRecord
}

type eventRecord struct {
	item    api.Event
	deleted bool
}

type weblogRecord struct {
	item    api.Weblog
	deleted bool
}

type webhookRecord struct {
	item    api.Webhook
	deleted bool
}

func NewService() *Service {
	svc := &Service{
		events:   map[openapi_types.UUID]*eventRecord{},
		weblogs:  map[openapi_types.UUID]*weblogRecord{},
		webhooks: map[openapi_types.UUID]*webhookRecord{},
	}

	for i := 0; i < 3; i++ {
		svc.addSeedEvent("auth")
		svc.addSeedWeblog(fmt.Sprintf("weblog-%d", i+1))
	}
	svc.CreateWebhook(context.Background(), api.WebhookCreate{
		EventCategory: api.LogEventCategoryAuth,
		TargetUrl:     "https://example.com/hooks/auth",
	})

	return svc
}

func (s *Service) RunHealthCheck(req api.HealthCheckRequest) api.HealthCheckResult {
	return runRealHealthCheck(req)
}

func (s *Service) ListWeblogs(params api.ListWeblogsParams) api.WeblogList {
	if s.db != nil {
		return s.dbListWeblogs(params)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return memoryListWeblogs(s.weblogs, params)
}

func (s *Service) GetWeblog(weblogID openapi_types.UUID) (api.Weblog, error) {
	if s.db != nil {
		return s.dbGetWeblog(weblogID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.weblogs[weblogID]
	if !ok || rec.deleted {
		return api.Weblog{}, ErrWeblogNotFound
	}
	return rec.item, nil
}

func (s *Service) DeleteWeblog(weblogID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbDeleteWeblog(weblogID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.weblogs[weblogID]
	if !ok || rec.deleted {
		return ErrWeblogNotFound
	}
	rec.deleted = true
	return nil
}

func (s *Service) DeleteWeblogs(req api.BulkIdRequest) api.BulkDeleteResult {
	if s.db != nil {
		return s.dbDeleteWeblogs(req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var deleted int32
	for _, id := range req.Ids {
		rec, ok := s.weblogs[id]
		if !ok || rec.deleted {
			continue
		}
		rec.deleted = true
		deleted++
	}
	return api.BulkDeleteResult{DeletedCount: deleted}
}

func (s *Service) ListEvents(params api.ListEventsParams) api.EventList {
	if s.db != nil {
		return s.dbListEvents(params)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return memoryListEvents(s.events, params)
}

func (s *Service) GetEvent(eventID openapi_types.UUID) (api.Event, error) {
	if s.db != nil {
		return s.dbGetEvent(eventID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.events[eventID]
	if !ok || rec.deleted {
		return api.Event{}, ErrEventNotFound
	}
	return rec.item, nil
}

func (s *Service) DeleteEvent(eventID openapi_types.UUID, deletedBy uuid.NullUUID) error {
	if s.db != nil {
		return s.dbDeleteEvent(eventID, deletedBy)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.events[eventID]
	if !ok || rec.deleted {
		return ErrEventNotFound
	}
	rec.deleted = true
	return nil
}

func (s *Service) DeleteEvents(req api.BulkIdRequest, deletedBy uuid.NullUUID) api.BulkDeleteResult {
	if s.db != nil {
		return s.dbDeleteEvents(req, deletedBy)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var deleted int32
	for _, id := range req.Ids {
		rec, ok := s.events[id]
		if !ok || rec.deleted {
			continue
		}
		rec.deleted = true
		deleted++
	}
	return api.BulkDeleteResult{DeletedCount: deleted}
}

func (s *Service) ListWebhooks() api.WebhookList {
	if s.db != nil {
		return s.dbListWebhooks()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]api.Webhook, 0, len(s.webhooks))
	for _, rec := range s.webhooks {
		if rec.deleted {
			continue
		}
		items = append(items, rec.item)
	}
	return api.WebhookList{Data: items, NextCursor: nil}
}

func (s *Service) CreateWebhook(ctx context.Context, req api.WebhookCreate) api.Webhook {
	if s.db != nil {
		return s.dbCreateWebhook(ctx, req)
	}
	now := time.Now().UTC()
	active := true
	if req.Active != nil {
		active = *req.Active
	}

	item := api.Webhook{
		Id:            newUUID(),
		EventCategory: req.EventCategory,
		TargetUrl:     req.TargetUrl,
		Active:        active,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.webhooks[item.Id] = &webhookRecord{item: item}
	return item
}

func (s *Service) GetWebhook(webhookID openapi_types.UUID) (api.Webhook, error) {
	if s.db != nil {
		return s.dbGetWebhook(webhookID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.webhooks[webhookID]
	if !ok || rec.deleted {
		return api.Webhook{}, ErrWebhookNotFound
	}
	return rec.item, nil
}

func (s *Service) UpdateWebhook(ctx context.Context, webhookID openapi_types.UUID, req api.WebhookUpdate) (api.Webhook, error) {
	if s.db != nil {
		return s.dbUpdateWebhook(ctx, webhookID, req)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.webhooks[webhookID]
	if !ok || rec.deleted {
		return api.Webhook{}, ErrWebhookNotFound
	}
	if req.Active != nil {
		rec.item.Active = *req.Active
	}
	if req.EventCategory != nil {
		rec.item.EventCategory = *req.EventCategory
	}
	if req.TargetUrl != nil {
		rec.item.TargetUrl = *req.TargetUrl
	}
	rec.item.UpdatedAt = time.Now().UTC()
	return rec.item, nil
}

func (s *Service) DeleteWebhook(ctx context.Context, webhookID openapi_types.UUID) error {
	if s.db != nil {
		return s.dbDeleteWebhook(ctx, webhookID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.webhooks[webhookID]
	if !ok || rec.deleted {
		return ErrWebhookNotFound
	}
	rec.deleted = true
	return nil
}

func (s *Service) TestWebhook(webhookID openapi_types.UUID) (api.WebhookTestResult, error) {
	if s.db != nil {
		return s.dbTestWebhook(webhookID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.webhooks[webhookID]
	if !ok || rec.deleted {
		return api.WebhookTestResult{}, ErrWebhookNotFound
	}
	_ = rec
	excerpt := "OK"
	return api.WebhookTestResult{
		Delivered:       true,
		StatusCode:      200,
		ResponseExcerpt: &excerpt,
	}, nil
}

func (s *Service) GetBadgeCounts(userID openapi_types.UUID) api.BadgeCounts {
	if s.db != nil {
		return s.dbGetBadgeCounts(userID)
	}
	return api.BadgeCounts{}
}

func (s *Service) MarkTabSeen(userID openapi_types.UUID, topic string) error {
	if s.db != nil {
		return s.dbMarkTabSeen(userID, topic)
	}
	return nil
}

// ListPortalEvents returns redacted portal events (no actor, session, or payload data).
func (s *Service) ListPortalEvents(params api.ListPortalEventsParams) api.PortalEventList {
	full := s.ListEvents(api.ListEventsParams{Limit: params.Limit, Cursor: params.Cursor})
	out := make([]api.PortalEvent, 0, len(full.Data))
	for _, e := range full.Data {
		out = append(out, api.PortalEvent{
			Id:         e.Id,
			Category:   e.Category,
			OccurredAt: e.OccurredAt,
			Severity:   e.Severity,
			Type:       e.Type,
		})
	}
	return api.PortalEventList{Data: out, NextCursor: full.NextCursor}
}

// ListPortalWeblogs returns redacted portal weblogs (no IP, actor, session, or headers).
func (s *Service) ListPortalWeblogs(params api.ListPortalWeblogsParams) api.PortalWeblogList {
	full := s.ListWeblogs(api.ListWeblogsParams{Limit: params.Limit, Cursor: params.Cursor})
	out := make([]api.PortalWeblog, 0, len(full.Data))
	for _, w := range full.Data {
		out = append(out, api.PortalWeblog{
			Id:         w.Id,
			Method:     w.Method,
			Path:       w.Path,
			OccurredAt: w.OccurredAt,
			StatusCode: w.StatusCode,
			DurationMs: w.DurationMs,
		})
	}
	return api.PortalWeblogList{Data: out, NextCursor: full.NextCursor}
}

func (s *Service) addSeedEvent(category string) {
	now := time.Now().UTC()
	payload := map[string]interface{}{"category": category, "action": "seed"}
	typ := "auth.login.success"
	sev := api.EventSeverityInfo
	id := newUUID()
	s.events[id] = &eventRecord{
		item: api.Event{
			Id:            id,
			Category:      api.LogEventCategory(category),
			Type:          &typ,
			Severity:      &sev,
			OccurredAt:    now,
			Authenticated: boolPtr(true),
			Payload:       &payload,
			Target:        strPtr("seed"),
		},
	}
}

func (s *Service) addSeedWeblog(path string) {
	now := time.Now().UTC()
	id := newUUID()
	s.weblogs[id] = &weblogRecord{
		item: api.Weblog{
			Id:         id,
			Method:     "GET",
			Path:       "/api/v1/" + path,
			OccurredAt: now,
		},
	}
}

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func newUUID() openapi_types.UUID {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("logs random uuid: %v", err))
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return openapi_types.UUID(buf)
}
