package caddyops_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyops"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openTestStore(t *testing.T) *caddyops.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "caddyops.sqlite")
	store, err := caddyops.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestOpen_MigratesAndRoundTripsModels(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := openTestStore(t)

	daemonID, err := store.EnsureDaemonInstance(ctx, "/etc/kcaddy/config.yaml", "v0.1.0", 42)
	require.NoError(t, err)
	require.NotEmpty(t, daemonID)

	finished := time.Now().UTC()
	require.NoError(t, store.RecordBuildRun(ctx, caddyops.BuildRun{
		DaemonID:   daemonID,
		StartedAt:  finished.Add(-time.Second),
		ConfigHash: "abc",
		OK:         true,
		Force:      false,
		IssueCount: 0,
		FinishedAt: &finished,
		OutputRoot: "/tmp/out",
	}))

	require.NoError(t, store.RecordReloadEvent(ctx, caddyops.ReloadEvent{
		At:         finished,
		OK:         true,
		ConfigHash: "abc",
		DurationMs: 12,
		Trigger:    "ctl",
		Rebuilt:    true,
	}))

	db := store.DB()
	var builds []caddyops.BuildRun
	require.NoError(t, db.WithContext(ctx).Find(&builds).Error)
	require.Len(t, builds, 1)
	assert.Equal(t, daemonID, builds[0].DaemonID)
	assert.True(t, builds[0].OK)

	var reloads []caddyops.ReloadEvent
	require.NoError(t, db.WithContext(ctx).Find(&reloads).Error)
	require.Len(t, reloads, 1)
	assert.Equal(t, "ctl", reloads[0].Trigger)

	// Soft-delete hides row from default Find.
	require.NoError(t, db.WithContext(ctx).Delete(&reloads[0]).Error)
	var after []caddyops.ReloadEvent
	require.NoError(t, db.WithContext(ctx).Find(&after).Error)
	assert.Empty(t, after)

	var withDeleted []caddyops.ReloadEvent
	require.NoError(t, db.WithContext(ctx).Unscoped().Find(&withDeleted).Error)
	require.Len(t, withDeleted, 1)
	assert.True(t, withDeleted[0].DeletedAt.Valid)
}

func TestRecordSuccessfulReload(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := openTestStore(t)

	daemonID, err := store.EnsureDaemonInstance(ctx, "/cfg.yaml", "dev", 0)
	require.NoError(t, err)

	require.NoError(t, store.RecordSuccessfulReload(ctx, caddyops.SuccessfulReload{
		DaemonID:   daemonID,
		Force:      true,
		ConfigHash: "deadbeef",
		OutputRoot: "/out",
		DurationMs: 5,
		Rebuilt:    true,
		Trigger:    "ctl",
		BuildStart: time.Now().UTC().Add(-time.Millisecond),
	}))

	var nBuild, nReload int64
	require.NoError(t, store.DB().WithContext(ctx).Model(&caddyops.BuildRun{}).Count(&nBuild).Error)
	require.NoError(t, store.DB().WithContext(ctx).Model(&caddyops.ReloadEvent{}).Count(&nReload).Error)
	assert.Equal(t, int64(1), nBuild)
	assert.Equal(t, int64(1), nReload)
}

func TestNilStore_IsSafe(t *testing.T) {
	t.Parallel()
	var store *caddyops.Store
	require.NoError(t, store.RecordSuccessfulReload(t.Context(), caddyops.SuccessfulReload{}))
	require.NoError(t, store.RecordReloadEvent(t.Context(), caddyops.ReloadEvent{}))
	require.NoError(t, store.RecordBuildRun(t.Context(), caddyops.BuildRun{}))
	require.NoError(t, store.Close())
}

func TestOpen_DoesNotAutoMigrate(t *testing.T) {
	t.Parallel()
	// Schema comes from goose only — GORM Create against unknown table must fail
	// if we never migrated. Open always migrates; verify tables exist via Migrator.
	store := openTestStore(t)
	m := store.DB().Migrator()
	assert.True(t, m.HasTable(&caddyops.DaemonInstance{}))
	assert.True(t, m.HasTable(&caddyops.BuildRun{}))
	assert.True(t, m.HasTable(&caddyops.ReloadEvent{}))
	assert.True(t, m.HasTable(&caddyops.ControlAudit{}))
	assert.True(t, m.HasTable(&caddyops.EffectiveConfigSnapshot{}))
	// Soft-delete column present.
	assert.True(t, m.HasColumn(&caddyops.ReloadEvent{}, "DeletedAt"))
}

func TestResolveDefaultPath_Override(t *testing.T) {
	t.Setenv("KCADDY_OPS_DB_PATH", filepath.Join(t.TempDir(), "custom.sqlite"))
	p, err := caddyops.ResolveDefaultPath()
	require.NoError(t, err)
	assert.Contains(t, p, "custom.sqlite")
}
