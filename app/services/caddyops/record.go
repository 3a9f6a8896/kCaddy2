package caddyops

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
)

// newID returns a UUIDv7 string (project standard).
func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// EnsureDaemonInstance inserts a DaemonInstance row and returns its ID.
func (s *Store) EnsureDaemonInstance(ctx context.Context, configPath, version string, caddyPID int) (string, error) {
	if s == nil {
		return "", nil
	}
	id, err := newID()
	if err != nil {
		return "", fmt.Errorf("caddyops: daemon id: %w", err)
	}
	host, _ := os.Hostname()
	now := time.Now().UTC()
	row := DaemonInstance{
		ID:         id,
		StartedAt:  now,
		ConfigPath: configPath,
		CaddyPID:   caddyPID,
		Hostname:   host,
		Version:    version,
		UpdatedAt:  now,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return "", fmt.Errorf("caddyops: create daemon instance: %w", err)
	}
	return id, nil
}

// RecordBuildRun inserts a BuildRun row.
func (s *Store) RecordBuildRun(ctx context.Context, br BuildRun) error {
	if s == nil {
		return nil
	}
	if br.ID == "" {
		id, err := newID()
		if err != nil {
			return fmt.Errorf("caddyops: build run id: %w", err)
		}
		br.ID = id
	}
	if err := s.db.WithContext(ctx).Create(&br).Error; err != nil {
		return fmt.Errorf("caddyops: record build run: %w", err)
	}
	return nil
}

// RecordReloadEvent inserts a ReloadEvent row.
func (s *Store) RecordReloadEvent(ctx context.Context, ev ReloadEvent) error {
	if s == nil {
		return nil
	}
	if ev.ID == "" {
		id, err := newID()
		if err != nil {
			return fmt.Errorf("caddyops: reload event id: %w", err)
		}
		ev.ID = id
	}
	if err := s.db.WithContext(ctx).Create(&ev).Error; err != nil {
		return fmt.Errorf("caddyops: record reload event: %w", err)
	}
	return nil
}

// SuccessfulReload is the minimal payload recorded after a successful control reload.
type SuccessfulReload struct {
	DaemonID   string
	Force      bool
	ConfigHash string
	OutputRoot string
	IssueCount int
	DurationMs int64
	Rebuilt    bool
	Skipped    bool
	Trigger    string // default "ctl"
	RequestID  string
	BuildStart time.Time
}

// RecordSuccessfulReload writes BuildRun + ReloadEvent. Nil-safe.
func (s *Store) RecordSuccessfulReload(ctx context.Context, info SuccessfulReload) error {
	if s == nil {
		return nil
	}
	now := time.Now().UTC()
	started := info.BuildStart
	if started.IsZero() {
		started = now
	}
	finished := now
	trigger := info.Trigger
	if trigger == "" {
		trigger = "ctl"
	}
	if err := s.RecordBuildRun(ctx, BuildRun{
		DaemonID:   info.DaemonID,
		StartedAt:  started,
		ConfigHash: info.ConfigHash,
		OK:         true,
		Force:      info.Force,
		IssueCount: info.IssueCount,
		FinishedAt: &finished,
		OutputRoot: info.OutputRoot,
	}); err != nil {
		return err
	}
	return s.RecordReloadEvent(ctx, ReloadEvent{
		At:         now,
		OK:         true,
		ConfigHash: info.ConfigHash,
		DurationMs: info.DurationMs,
		Trigger:    trigger,
		Rebuilt:    info.Rebuilt,
		Skipped:    info.Skipped,
		RequestID:  info.RequestID,
	})
}
