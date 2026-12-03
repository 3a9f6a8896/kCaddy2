package logs

import (
	"sort"
	"strings"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

func memoryListWeblogs(records map[openapi_types.UUID]*weblogRecord, params api.ListWeblogsParams) api.WeblogList {
	limit := normalizeLimit(params.Limit)
	if err := cursorDecodeError(params.Cursor); err != nil {
		return api.WeblogList{Data: []api.Weblog{}, NextCursor: nil}
	}
	filter := filterString(params.Filter)
	items := make([]api.Weblog, 0, len(records))
	for _, rec := range records {
		if rec.deleted {
			continue
		}
		if filter != nil && !memoryWeblogMatches(*filter, rec.item) {
			continue
		}
		items = append(items, rec.item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].OccurredAt.Equal(items[j].OccurredAt) {
			return uuid.UUID(items[i].Id).String() > uuid.UUID(items[j].Id).String()
		}
		return items[i].OccurredAt.After(items[j].OccurredAt)
	})
	items = memoryApplyCursor(items, params.Cursor, func(w api.Weblog) time.Time { return w.OccurredAt }, func(w api.Weblog) uuid.UUID {
		return uuid.UUID(w.Id)
	})
	next, page := nextCursorFromPage(items, limit, func(w api.Weblog) time.Time { return w.OccurredAt }, func(w api.Weblog) uuid.UUID {
		return uuid.UUID(w.Id)
	})
	return api.WeblogList{Data: page, NextCursor: next}
}

func memoryListEvents(records map[openapi_types.UUID]*eventRecord, params api.ListEventsParams) api.EventList {
	limit := normalizeLimit(params.Limit)
	if err := cursorDecodeError(params.Cursor); err != nil {
		return api.EventList{Data: []api.Event{}, NextCursor: nil}
	}
	filter := filterString(params.Filter)
	items := make([]api.Event, 0, len(records))
	for _, rec := range records {
		if rec.deleted {
			continue
		}
		if filter != nil && !memoryEventMatches(*filter, rec.item) {
			continue
		}
		items = append(items, rec.item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].OccurredAt.Equal(items[j].OccurredAt) {
			return uuid.UUID(items[i].Id).String() > uuid.UUID(items[j].Id).String()
		}
		return items[i].OccurredAt.After(items[j].OccurredAt)
	})
	items = memoryApplyCursor(items, params.Cursor, func(e api.Event) time.Time { return e.OccurredAt }, func(e api.Event) uuid.UUID {
		return uuid.UUID(e.Id)
	})
	next, page := nextCursorFromPage(items, limit, func(e api.Event) time.Time { return e.OccurredAt }, func(e api.Event) uuid.UUID {
		return uuid.UUID(e.Id)
	})
	return api.EventList{Data: page, NextCursor: next}
}

func memoryWeblogMatches(filter string, w api.Weblog) bool {
	f := strings.ToLower(filter)
	if strings.Contains(strings.ToLower(w.Method), f) {
		return true
	}
	if strings.Contains(strings.ToLower(w.Path), f) {
		return true
	}
	if w.UserAlias != nil && strings.Contains(strings.ToLower(*w.UserAlias), f) {
		return true
	}
	return false
}

func memoryEventMatches(filter string, e api.Event) bool {
	f := strings.ToLower(filter)
	if strings.Contains(strings.ToLower(string(e.Category)), f) {
		return true
	}
	if e.Type != nil && strings.Contains(strings.ToLower(*e.Type), f) {
		return true
	}
	if e.Target != nil && strings.Contains(strings.ToLower(*e.Target), f) {
		return true
	}
	if e.ActorAlias != nil && strings.Contains(strings.ToLower(*e.ActorAlias), f) {
		return true
	}
	return false
}

func memoryApplyCursor[T any](
	items []T,
	cursor *api.Cursor,
	occurredAt func(T) time.Time,
	id func(T) uuid.UUID,
) []T {
	if cursor == nil {
		return items
	}
	c := string(*cursor)
	tok, ok := decodeCursor(&c)
	if !ok {
		return items
	}
	out := make([]T, 0, len(items))
	for _, item := range items {
		at := occurredAt(item)
		itemID := id(item)
		if at.Before(tok.OccurredAt) {
			out = append(out, item)
			continue
		}
		if at.Equal(tok.OccurredAt) && itemID.String() < tok.ID.String() {
			out = append(out, item)
		}
	}
	return out
}
