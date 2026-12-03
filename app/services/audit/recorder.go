// Package audit records append-only events and dispatches webhook fan-out.
package audit

import (
	"context"
	"sync"
)

// Recorder persists audit events.
type Recorder interface {
	Record(ctx context.Context, entry Entry)
}

// Entry is one append-only audit event (taxonomy v1).
type Entry struct {
	Category      string
	Type          string
	Severity      string
	Target        *string
	Authenticated bool
	Payload       map[string]any
}

type nopRecorder struct{}

func (nopRecorder) Record(context.Context, Entry) {}

// Default is the process-wide recorder (memory or DB).
var Default Recorder = nopRecorder{}

// SetDefault installs the active recorder.
func SetDefault(r Recorder) {
	if r == nil {
		Default = nopRecorder{}
		return
	}
	Default = r
}

// Record writes via Default.
func Record(ctx context.Context, entry Entry) {
	Default.Record(ctx, entry)
}

// Hook runs after an event is recorded (WS broadcast, webhook fan-out).
type Hook func(eventID, category string)

var afterRecord Hook

// SetAfterRecord registers a post-record hook (wired from http server startup).
func SetAfterRecord(h Hook) {
	afterRecord = h
}

// MemoryRecorder stores events in-process for dual-mode parity.
type MemoryRecorder struct {
	mu     sync.Mutex
	events []Entry
}

// NewMemoryRecorder returns an in-memory recorder.
func NewMemoryRecorder() *MemoryRecorder {
	return &MemoryRecorder{events: []Entry{}}
}

// Record appends and broadcasts live updates.
func (m *MemoryRecorder) Record(ctx context.Context, entry Entry) {
	entry.Payload = RedactPayload(entry.Payload)
	m.mu.Lock()
	m.events = append(m.events, entry)
	m.mu.Unlock()
	if afterRecord != nil {
		afterRecord("memory", entry.Category)
	}
}

// Events returns a snapshot of recorded events (tests).
func (m *MemoryRecorder) Events() []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Entry, len(m.events))
	copy(out, m.events)
	return out
}
