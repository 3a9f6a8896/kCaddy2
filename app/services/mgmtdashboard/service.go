package mgmtdashboard

import (
	"context"
	"errors"
	"strings"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
)

// Service aggregates existing mgmt / globallogger ports into one dashboard snapshot.
type Service struct {
	cfg   ConfigReader
	procs ProcessLister
	logs  LogQuerier
	now   func() time.Time
}

// Option configures Service.
type Option func(*Service)

// WithNow overrides the snapshot clock (tests).
func WithNow(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// New constructs a dashboard aggregator. Ports may be nil (soft-fail to JSON null).
func New(deps Deps, opts ...Option) *Service {
	s := &Service{
		cfg:   deps.Config,
		procs: deps.Processes,
		logs:  deps.Logs,
		now:   func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Stats folds config, processes, and log ports. Individual source failures become
// JSON nulls; the snapshot itself still succeeds.
func (s *Service) Stats(ctx context.Context) (api.MgmtDashboardStats, error) {
	now := time.Now().UTC()
	if s != nil && s.now != nil {
		now = s.now().UTC()
	}
	out := api.MgmtDashboardStats{UpdatedAt: now}
	if s == nil {
		return out, nil
	}

	out.SitesTotal = s.sitesTotal(ctx)
	s.fillProcesses(ctx, &out)
	s.fillLogCounts(ctx, &out)
	s.fillSourceFiles(&out)
	return out, nil
}

func (s *Service) sitesTotal(ctx context.Context) *int64 {
	if s.cfg == nil {
		return nil
	}
	doc, err := s.cfg.ReadConfig(ctx)
	if err != nil {
		return nil
	}
	if doc.Exists != nil && !*doc.Exists {
		return nil
	}
	if strings.TrimSpace(doc.Content) == "" {
		return nil
	}
	decoded, issues := caddyconfig.Decode([]byte(doc.Content))
	if decoded == nil || decodeFailed(issues) {
		return nil
	}
	n := int64(len(decoded.Sites))
	return &n
}

func decodeFailed(issues []caddyconfig.Issue) bool {
	for _, iss := range issues {
		if iss.Severity == caddyconfig.SeverityError && (iss.Code == "yaml.parse" || iss.Code == "yaml.root_kind") {
			return true
		}
	}
	return false
}

func (s *Service) fillProcesses(ctx context.Context, out *api.MgmtDashboardStats) {
	if s.procs == nil {
		return
	}
	list, err := s.procs.ListProcesses(ctx)
	if err != nil {
		if errors.Is(err, mgmt.ErrCaddyUnreachable) {
			return
		}
		return
	}
	total := int64(len(list.Data))
	var running int64
	var memSum int64
	var cpuSum float32
	var haveMem, haveCPU bool
	for _, row := range list.Data {
		if row.Running {
			running++
		}
		if row.MemoryRssBytes != nil {
			memSum += *row.MemoryRssBytes
			haveMem = true
		}
		if row.CpuPercent != nil {
			cpuSum += *row.CpuPercent
			haveCPU = true
		}
	}
	out.ProcessesTotal = &total
	out.ProcessesRunning = &running
	if !list.MetricsAvailable {
		return
	}
	if len(list.Data) == 0 {
		haveMem, haveCPU = true, true
	}
	if haveMem {
		out.MemBytes = &memSum
	}
	if haveCPU {
		out.CpuPercent = &cpuSum
	}
}

func (s *Service) fillLogCounts(ctx context.Context, out *api.MgmtDashboardStats) {
	if s.logs == nil {
		return
	}
	res, err := s.logs.Count(ctx)
	if err != nil {
		return
	}
	if res == nil {
		return
	}
	req := res.RequestsTotal
	waf := res.WafHitsTotal
	out.RequestsTotal = &req
	out.WafHitsTotal = &waf
}

func (s *Service) fillSourceFiles(out *api.MgmtDashboardStats) {
	if s.logs == nil {
		return
	}
	dir := strings.TrimSpace(s.logs.LogDir())
	if dir == "" {
		return
	}
	sf := globallogger.CountSourceFiles(dir)
	if sf == nil || !sf.DirectoryExists {
		return
	}
	files := int64(sf.Total)
	bytes := sf.AuditBytes + sf.WafBytes
	out.LogFilesTotal = &files
	out.LogBytes = &bytes
}
