package mgmtdashboard_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtdashboard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var fixedNow = time.Date(2026, 8, 27, 17, 0, 0, 0, time.UTC)

type stubConfig struct {
	doc api.KcaddyConfigDocument
	err error
}

func (s stubConfig) ReadConfig(context.Context) (api.KcaddyConfigDocument, error) {
	return s.doc, s.err
}

type stubProcesses struct {
	list api.ProcessList
	err  error
}

func (s stubProcesses) ListProcesses(context.Context) (api.ProcessList, error) {
	return s.list, s.err
}

type stubLogs struct {
	counts *globallogger.CountResult
	err    error
	dir    string
}

func (s stubLogs) Count(context.Context) (*globallogger.CountResult, error) {
	return s.counts, s.err
}

func (s stubLogs) LogDir() string { return s.dir }

func i64(v int64) *int64     { return &v }
func f32(v float32) *float32 { return &v }
func exists(v bool) *bool    { return &v }

func emptyReadableYAML() string {
	return "helpers:\n  headers: {}\n  filters: {}\n"
}

func twoSiteYAML() string {
	return `helpers:
  headers: {}
  filters: {}
sites:
  - domains: a.example
    sitename: a
    handle:
      - mode: none
  - domains: b.example
    sitename: b
    handle:
      - mode: none
`
}

func newSvc(t *testing.T, cfg mgmtdashboard.ConfigReader, procs mgmtdashboard.ProcessLister, logs mgmtdashboard.LogQuerier) *mgmtdashboard.Service {
	t.Helper()
	return mgmtdashboard.New(mgmtdashboard.Deps{
		Config:    cfg,
		Processes: procs,
		Logs:      logs,
	}, mgmtdashboard.WithNow(func() time.Time { return fixedNow }))
}

func TestDashboardStats_SoftFailMap(t *testing.T) {
	t.Parallel()

	upLogsDir := t.TempDir()
	zeroCounts := &globallogger.CountResult{}
	zeroCPU := float32(0)
	zeroMem := int64(0)

	cases := []struct {
		name string
		cfg  mgmtdashboard.ConfigReader
		proc mgmtdashboard.ProcessLister
		logs mgmtdashboard.LogQuerier
		want api.MgmtDashboardStats
	}{
		{
			name: "unread yaml → sites_total null",
			cfg:  stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(false), Content: ""}},
			proc: stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
			logs: stubLogs{counts: zeroCounts, dir: upLogsDir},
			want: api.MgmtDashboardStats{
				SitesTotal:       nil,
				RequestsTotal:    i64(0),
				WafHitsTotal:     i64(0),
				LogFilesTotal:    i64(0),
				LogBytes:         i64(0),
				CpuPercent:       &zeroCPU,
				MemBytes:         &zeroMem,
				ProcessesTotal:   i64(0),
				ProcessesRunning: i64(0),
				UpdatedAt:        fixedNow,
			},
		},
		{
			name: "ErrNotBuilt / nil querier → request/WAF null",
			cfg:  stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
			proc: stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
			logs: stubLogs{err: globallogger.ErrNotBuilt, dir: upLogsDir},
			want: api.MgmtDashboardStats{
				SitesTotal:       i64(0),
				RequestsTotal:    nil,
				WafHitsTotal:     nil,
				LogFilesTotal:    i64(0),
				LogBytes:         i64(0),
				CpuPercent:       &zeroCPU,
				MemBytes:         &zeroMem,
				ProcessesTotal:   i64(0),
				ProcessesRunning: i64(0),
				UpdatedAt:        fixedNow,
			},
		},
		{
			name: "ErrCaddyUnreachable → process family null",
			cfg:  stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
			proc: stubProcesses{err: mgmt.ErrCaddyUnreachable},
			logs: stubLogs{counts: zeroCounts, dir: upLogsDir},
			want: api.MgmtDashboardStats{
				SitesTotal:       i64(0),
				RequestsTotal:    i64(0),
				WafHitsTotal:     i64(0),
				LogFilesTotal:    i64(0),
				LogBytes:         i64(0),
				CpuPercent:       nil,
				MemBytes:         nil,
				ProcessesTotal:   nil,
				ProcessesRunning: nil,
				UpdatedAt:        fixedNow,
			},
		},
		{
			name: "metrics_available=false → mem/cpu null with counts set",
			cfg:  stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
			proc: stubProcesses{list: api.ProcessList{
				MetricsAvailable: false,
				Data: []api.ProcessInfo{
					{Name: "kcaddyd", Running: true, MemoryRssBytes: i64(100), CpuPercent: f32(1.5)},
					{Name: "caddy", Running: false, MemoryRssBytes: i64(50), CpuPercent: f32(0.5)},
				},
			}},
			logs: stubLogs{counts: zeroCounts, dir: upLogsDir},
			want: api.MgmtDashboardStats{
				SitesTotal:       i64(0),
				RequestsTotal:    i64(0),
				WafHitsTotal:     i64(0),
				LogFilesTotal:    i64(0),
				LogBytes:         i64(0),
				CpuPercent:       nil,
				MemBytes:         nil,
				ProcessesTotal:   i64(2),
				ProcessesRunning: i64(1),
				UpdatedAt:        fixedNow,
			},
		},
		{
			name: "missing dir → log fields null",
			cfg:  stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
			proc: stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
			logs: stubLogs{counts: zeroCounts, dir: ""},
			want: api.MgmtDashboardStats{
				SitesTotal:       i64(0),
				RequestsTotal:    i64(0),
				WafHitsTotal:     i64(0),
				LogFilesTotal:    nil,
				LogBytes:         nil,
				CpuPercent:       &zeroCPU,
				MemBytes:         &zeroMem,
				ProcessesTotal:   i64(0),
				ProcessesRunning: i64(0),
				UpdatedAt:        fixedNow,
			},
		},
		{
			name: "all-up zeros → all 0",
			cfg:  stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
			proc: stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
			logs: stubLogs{counts: zeroCounts, dir: upLogsDir},
			want: api.MgmtDashboardStats{
				SitesTotal:       i64(0),
				RequestsTotal:    i64(0),
				WafHitsTotal:     i64(0),
				LogFilesTotal:    i64(0),
				LogBytes:         i64(0),
				CpuPercent:       &zeroCPU,
				MemBytes:         &zeroMem,
				ProcessesTotal:   i64(0),
				ProcessesRunning: i64(0),
				UpdatedAt:        fixedNow,
			},
		},
		{
			name: "all sources down → all metrics null, updated_at set",
			cfg:  stubConfig{err: errors.New("unread")},
			proc: stubProcesses{err: mgmt.ErrCaddyUnreachable},
			logs: nil,
			want: api.MgmtDashboardStats{
				UpdatedAt: fixedNow,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newSvc(t, tc.cfg, tc.proc, tc.logs)
			got, err := svc.Stats(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestDashboardStats_NilQuerierNullsDuckDBFields(t *testing.T) {
	t.Parallel()
	svc := newSvc(t,
		stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
		stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
		nil,
	)
	got, err := svc.Stats(t.Context())
	require.NoError(t, err)
	assert.Nil(t, got.RequestsTotal)
	assert.Nil(t, got.WafHitsTotal)
}

func TestDashboardStats_DirectoryExistsFalseNullsLogFields(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "global-logger-missing")
	svc := newSvc(t,
		stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
		stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
		stubLogs{counts: &globallogger.CountResult{}, dir: missing},
	)
	got, err := svc.Stats(t.Context())
	require.NoError(t, err)
	assert.Nil(t, got.LogFilesTotal)
	assert.Nil(t, got.LogBytes)
}

func TestDashboardStats_EmptyContentAndDecodeFailNullSites(t *testing.T) {
	t.Parallel()
	upLogsDir := t.TempDir()
	cases := []struct {
		name string
		doc  api.KcaddyConfigDocument
		err  error
	}{
		{name: "empty content", doc: api.KcaddyConfigDocument{Exists: exists(true), Content: "   "}},
		{name: "decode fail", doc: api.KcaddyConfigDocument{Exists: exists(true), Content: "["}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := newSvc(t, stubConfig{doc: tc.doc, err: tc.err},
				stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
				stubLogs{counts: &globallogger.CountResult{}, dir: upLogsDir})
			got, err := svc.Stats(t.Context())
			require.NoError(t, err)
			assert.Nil(t, got.SitesTotal)
		})
	}
}

func TestDashboardStats_TwoProcessRowsSumPresentMetrics(t *testing.T) {
	t.Parallel()
	svc := newSvc(t,
		stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: twoSiteYAML()}},
		stubProcesses{list: api.ProcessList{
			MetricsAvailable: true,
			Data: []api.ProcessInfo{
				{Name: "kcaddyd", Running: true, MemoryRssBytes: i64(100), CpuPercent: f32(1.25)},
				{Name: "caddy", Running: true, MemoryRssBytes: i64(40), CpuPercent: f32(0.75)},
			},
		}},
		stubLogs{counts: &globallogger.CountResult{RequestsTotal: 9, WafHitsTotal: 2}, dir: t.TempDir()},
	)
	got, err := svc.Stats(t.Context())
	require.NoError(t, err)
	require.NotNil(t, got.SitesTotal)
	assert.EqualValues(t, 2, *got.SitesTotal)
	require.NotNil(t, got.ProcessesTotal)
	assert.EqualValues(t, 2, *got.ProcessesTotal)
	require.NotNil(t, got.ProcessesRunning)
	assert.EqualValues(t, 2, *got.ProcessesRunning)
	require.NotNil(t, got.MemBytes)
	assert.EqualValues(t, 140, *got.MemBytes)
	require.NotNil(t, got.CpuPercent)
	assert.InDelta(t, 2.0, float64(*got.CpuPercent), 0.001)
	require.NotNil(t, got.RequestsTotal)
	assert.EqualValues(t, 9, *got.RequestsTotal)
	require.NotNil(t, got.WafHitsTotal)
	assert.EqualValues(t, 2, *got.WafHitsTotal)
}

func TestDashboardStats_LogBytesAreAuditPlusWAF(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.jsonl"), []byte("aaaa"), 0o640))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "alpha.waf.jsonl"), []byte("bbbbbb"), 0o640))

	svc := newSvc(t,
		stubConfig{doc: api.KcaddyConfigDocument{Exists: exists(true), Content: emptyReadableYAML()}},
		stubProcesses{list: api.ProcessList{MetricsAvailable: true}},
		stubLogs{counts: &globallogger.CountResult{}, dir: dir},
	)
	got, err := svc.Stats(t.Context())
	require.NoError(t, err)
	require.NotNil(t, got.LogFilesTotal)
	assert.EqualValues(t, 2, *got.LogFilesTotal)
	require.NotNil(t, got.LogBytes)
	assert.EqualValues(t, 10, *got.LogBytes)
}

func TestDashboardStats_UpdatedAtIsUTC(t *testing.T) {
	t.Parallel()
	svc := mgmtdashboard.New(mgmtdashboard.Deps{
		Config:    stubConfig{err: errors.New("unread")},
		Processes: stubProcesses{err: mgmt.ErrCaddyUnreachable},
	})
	got, err := svc.Stats(t.Context())
	require.NoError(t, err)
	assert.Equal(t, time.UTC, got.UpdatedAt.Location())
	assert.False(t, got.UpdatedAt.IsZero())
}
