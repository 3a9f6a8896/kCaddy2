package mgmt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
)

const maxKcaddyConfigBytes = 1 << 20 // 1 MiB (R2/P2)

var (
	ErrConfigConflict   = errors.New("mgmt: config sha conflict")
	ErrConfigInvalid    = errors.New("mgmt: config validation failed")
	ErrConfigEmpty      = errors.New("mgmt: config content empty")
	ErrConfigOversize   = errors.New("mgmt: config content oversize")
	ErrCaddyUnreachable = errors.New("mgmt: kcaddyd unreachable")
)

// CaddyDaemon is the subset of caddydclient used by mgmt control/processes.
type CaddyDaemon interface {
	Status(ctx context.Context) (caddydclient.StatusResponse, error)
	Reload(ctx context.Context, force bool) (caddydclient.ReloadResponse, error)
	Restart(ctx context.Context, graceMs int64) (caddydclient.ReloadResponse, error)
	Stop(ctx context.Context, graceMs int64) (caddydclient.StopResponse, error)
	Start(ctx context.Context) (caddydclient.ReloadResponse, error)
	Processes(ctx context.Context) (caddydclient.ProcessList, error)
}

// ResolveKcaddyConfigPath returns the redirector kcaddy.yaml SSOT path.
func ResolveKcaddyConfigPath() (string, error) {
	raw := strings.TrimSpace(os.Getenv(globallogger.EnvRedirectorConfig))
	if raw == "" {
		raw = "config/kcaddy.yaml"
	}
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw), nil
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	return abs, nil
}

// ForEngagement returns a view of s bound to one engagement's kcaddy.yaml and daemon client.
// A nil caddy makes Control/ListProcesses report ErrCaddyUnreachable.
func (s *Service) ForEngagement(configPath string, caddy CaddyDaemon) *Service {
	return &Service{draftDir: s.draftDir, db: s.db, kcaddyConfigPath: configPath, caddy: caddy}
}

// ConfigPath returns the resolved absolute kcaddy.yaml path.
func (s *Service) ConfigPath() string {
	if s == nil {
		return ""
	}
	return s.kcaddyConfigPath
}

func allowedRootBase(configPath string) string {
	if base := strings.TrimSpace(os.Getenv("KCADDY_ROOT")); base != "" {
		return filepath.Clean(base)
	}
	return filepath.Clean(filepath.Dir(configPath))
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Service) daemonConfigSHA(ctx context.Context) string {
	if s.caddy == nil {
		return ""
	}
	st, err := s.caddy.Status(ctx)
	if err != nil {
		return ""
	}
	return st.ConfigSHA256
}

// ReadConfig reads on-disk kcaddy.yaml and computes pending_reload (R6/P6).
func (s *Service) ReadConfig(ctx context.Context) (api.KcaddyConfigDocument, error) {
	path := s.ConfigPath()
	if path == "" {
		return api.KcaddyConfigDocument{}, fmt.Errorf("mgmt: config path not set")
	}

	doc := api.KcaddyConfigDocument{Path: path}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			exists := false
			doc.Exists = &exists
			doc.Content = ""
			doc.SizeBytes = 0
			return doc, nil
		}
		return api.KcaddyConfigDocument{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return api.KcaddyConfigDocument{}, err
	}
	exists := true
	doc.Exists = &exists
	doc.Content = string(data)
	doc.SizeBytes = int64(len(data))
	sha := sha256Hex(data)
	doc.Sha256 = &sha
	mt := info.ModTime().UTC()
	doc.Mtime = &mt

	if daemonSHA := s.daemonConfigSHA(ctx); daemonSHA != "" && sha != daemonSHA {
		pending := true
		doc.PendingReload = &pending
	} else if daemonSHA != "" && sha == daemonSHA {
		pending := false
		doc.PendingReload = &pending
	}
	return doc, nil
}

// WriteConfig atomically writes kcaddy.yaml with optimistic concurrency (R4/P4).
func (s *Service) WriteConfig(ctx context.Context, content string, ifMatchSHA *string) (api.KcaddyConfigDocument, error) {
	if strings.TrimSpace(content) == "" {
		return api.KcaddyConfigDocument{}, ErrConfigEmpty
	}
	if len(content) > maxKcaddyConfigBytes {
		return api.KcaddyConfigDocument{}, ErrConfigOversize
	}

	path := s.ConfigPath()
	if path == "" {
		return api.KcaddyConfigDocument{}, fmt.Errorf("mgmt: config path not set")
	}

	if err := s.validateContent(content, path); err != nil {
		return api.KcaddyConfigDocument{}, err
	}

	// The existence check, sha comparison and write share one process-wide
	// lock per path: ForEngagement builds a Service per request, so a mutex on
	// Service would not serialise concurrent saves. The lock is not reentrant
	// and is released before ReadConfig.
	writeErr := func() error {
		unlock := atomicfile.Lock(atomicfile.Key(path))
		defer unlock()

		_, statErr := os.Stat(path)
		fileExists := statErr == nil
		if fileExists {
			if ifMatchSHA == nil || strings.TrimSpace(*ifMatchSHA) == "" {
				return ErrConfigConflict
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if sha256Hex(data) != strings.TrimSpace(*ifMatchSHA) {
				return ErrConfigConflict
			}
		}

		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		return atomicfile.Write(path, []byte(content), 0o600)
	}()
	if writeErr != nil {
		return api.KcaddyConfigDocument{}, writeErr
	}
	_ = ctx // disk-only; no daemon hop
	return s.ReadConfig(context.Background())
}

func (s *Service) validateContent(content, configPath string) error {
	doc, decIssues := caddyconfig.Decode([]byte(content))
	var bag caddyconfig.IssueBag
	for _, iss := range decIssues {
		bag.Add(iss)
	}
	if doc != nil {
		caddyconfig.Validate(doc, &bag)
		caddyconfig.ValidateRootJail(doc, allowedRootBase(configPath), &bag)
	}
	for _, iss := range bag.Items() {
		if iss.Severity == caddyconfig.SeverityError {
			return fmt.Errorf("%w: %s (%s)", ErrConfigInvalid, iss.Message, iss.Code)
		}
	}
	return nil
}

// ValidateConfig parse-only validate; nil content reads disk.
func (s *Service) ValidateConfig(ctx context.Context, content *string) (api.ConfigValidateResult, error) {
	_ = ctx
	path := s.ConfigPath()
	if path == "" {
		return api.ConfigValidateResult{}, fmt.Errorf("mgmt: config path not set")
	}

	var data []byte
	source := api.Disk
	if content != nil {
		source = api.Body
		if len(*content) > maxKcaddyConfigBytes {
			return api.ConfigValidateResult{}, ErrConfigOversize
		}
		data = []byte(*content)
	} else {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				data = nil
			} else {
				return api.ConfigValidateResult{}, err
			}
		}
	}

	doc, decIssues := caddyconfig.Decode(data)
	var bag caddyconfig.IssueBag
	for _, iss := range decIssues {
		bag.Add(iss)
	}
	if doc != nil {
		caddyconfig.Validate(doc, &bag)
		caddyconfig.ValidateRootJail(doc, allowedRootBase(path), &bag)
	}

	out := api.ConfigValidateResult{Source: source, Valid: true}
	for _, iss := range bag.Items() {
		sev := api.ConfigValidateResultIssuesSeverityError
		if iss.Severity == caddyconfig.SeverityWarning {
			sev = api.ConfigValidateResultIssuesSeverityWarning
		} else {
			out.Valid = false
		}
		code := iss.Code
		line := int32(iss.Line)
		col := int32(iss.Column)
		p := iss.Path
		out.Issues = append(out.Issues, struct {
			Code     *string                                 `json:"code,omitempty"`
			Column   *int32                                  `json:"column,omitempty"`
			Line     *int32                                  `json:"line,omitempty"`
			Message  string                                  `json:"message"`
			Path     *string                                 `json:"path,omitempty"`
			Severity *api.ConfigValidateResultIssuesSeverity `json:"severity,omitempty"`
		}{
			Code: &code, Column: &col, Line: &line, Message: iss.Message, Path: &p, Severity: &sev,
		})
	}
	return out, nil
}

// Control runs a daemon control action via caddydclient.
func (s *Service) Control(ctx context.Context, action string, req api.ConfigControlRequest) (api.ConfigControlResult, error) {
	if s.caddy == nil {
		return api.ConfigControlResult{}, ErrCaddyUnreachable
	}

	st, _ := s.caddy.Status(ctx)
	result := api.ConfigControlResult{
		Action: api.ConfigControlResultAction(action),
		Ok:     false,
		State:  mapDaemonState(st.State),
	}
	if st.CaddyPID > 0 {
		pid := int32(st.CaddyPID)
		result.CaddyPid = &pid
	}
	if st.KcaddydPID > 0 {
		pid := int32(st.KcaddydPID)
		result.KcaddydPid = &pid
	}
	if st.ConfigSHA256 != "" {
		sha := st.ConfigSHA256
		result.ConfigSha256 = &sha
	}

	var err error
	switch action {
	case "reload":
		force := req.Force != nil && *req.Force
		var resp caddydclient.ReloadResponse
		resp, err = s.caddy.Reload(ctx, force)
		result.Ok = resp.OK
		if resp.ConfigSHA256 != "" {
			sha := resp.ConfigSHA256
			result.ConfigSha256 = &sha
		}
		if resp.DurationMs > 0 {
			d := resp.DurationMs
			result.DurationMs = &d
		}
		if resp.ErrorSummary != "" {
			sum := resp.ErrorSummary
			result.ErrorSummary = &sum
		}
	case "restart":
		grace := int64(0)
		if req.GraceMs != nil {
			grace = *req.GraceMs
		}
		var resp caddydclient.ReloadResponse
		resp, err = s.caddy.Restart(ctx, grace)
		result.Ok = resp.OK
		if resp.ConfigSHA256 != "" {
			sha := resp.ConfigSHA256
			result.ConfigSha256 = &sha
		}
		if resp.DurationMs > 0 {
			d := resp.DurationMs
			result.DurationMs = &d
		}
		if resp.ErrorSummary != "" {
			sum := resp.ErrorSummary
			result.ErrorSummary = &sum
		}
	case "stop":
		grace := int64(0)
		if req.GraceMs != nil {
			grace = *req.GraceMs
		}
		_, err = s.caddy.Stop(ctx, grace)
		result.Ok = err == nil
		result.State = api.ConfigControlResultStateStopped
	case "start":
		var resp caddydclient.ReloadResponse
		resp, err = s.caddy.Start(ctx)
		result.Ok = resp.OK
		if resp.ConfigSHA256 != "" {
			sha := resp.ConfigSHA256
			result.ConfigSha256 = &sha
		}
		if resp.DurationMs > 0 {
			d := resp.DurationMs
			result.DurationMs = &d
		}
		if resp.ErrorSummary != "" {
			sum := resp.ErrorSummary
			result.ErrorSummary = &sum
		}
		result.State = api.ConfigControlResultStateRunning
	default:
		return api.ConfigControlResult{}, fmt.Errorf("mgmt: unknown control action %q", action)
	}

	if err != nil {
		if errors.Is(err, caddydclient.ErrUnreachable) {
			return api.ConfigControlResult{}, fmt.Errorf("%w: %w", ErrCaddyUnreachable, err)
		}
		var httpErr *caddydclient.HTTPError
		if errors.As(err, &httpErr) {
			return result, httpErr
		}
		return result, err
	}
	if result.Ok {
		st2, stErr := s.caddy.Status(ctx)
		if stErr == nil {
			result.State = mapDaemonState(st2.State)
		}
	}
	return result, nil
}

// ListProcesses proxies GET /local/v1/processes.
func (s *Service) ListProcesses(ctx context.Context) (api.ProcessList, error) {
	if s.caddy == nil {
		return api.ProcessList{}, ErrCaddyUnreachable
	}
	pl, err := s.caddy.Processes(ctx)
	if err != nil {
		if errors.Is(err, caddydclient.ErrUnreachable) {
			return api.ProcessList{}, fmt.Errorf("%w: %w", ErrCaddyUnreachable, err)
		}
		return api.ProcessList{}, err
	}
	return mapProcessList(pl), nil
}

func mapDaemonState(state string) api.ConfigControlResultState {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "running":
		return api.ConfigControlResultStateRunning
	case "starting":
		return api.ConfigControlResultStateStarting
	case "stopped":
		return api.ConfigControlResultStateStopped
	case "degraded":
		return api.ConfigControlResultStateDegraded
	default:
		return api.ConfigControlResultStateDegraded
	}
}

func mapProcessList(pl caddydclient.ProcessList) api.ProcessList {
	out := api.ProcessList{
		KcaddydReachable: pl.KcaddydReachable,
		MetricsAvailable: pl.MetricsAvailable,
	}
	if pl.MetricsWarning != "" {
		w := pl.MetricsWarning
		out.MetricsWarning = &w
	}
	for _, p := range pl.Data {
		out.Data = append(out.Data, mapProcessInfo(p))
	}
	return out
}

func mapProcessInfo(p caddydclient.ProcessInfo) api.ProcessInfo {
	name := api.ProcessInfoName(p.Name)
	pi := api.ProcessInfo{
		Name:    name,
		Pid:     int32(p.PID),
		Running: p.Running,
	}
	if p.PPID > 0 {
		ppid := int32(p.PPID)
		pi.Ppid = &ppid
	}
	if p.State != "" {
		st := p.State
		pi.State = &st
	}
	if p.CPUPercent > 0 {
		cpu := float32(p.CPUPercent)
		pi.CpuPercent = &cpu
	}
	if p.MemoryRSSBytes > 0 {
		mem := p.MemoryRSSBytes
		pi.MemoryRssBytes = &mem
	}
	if p.Threads > 0 {
		th := int32(p.Threads)
		pi.Threads = &th
	}
	if p.StartedAt != "" {
		if t, err := time.Parse(time.RFC3339, p.StartedAt); err == nil {
			pi.StartedAt = &t
		}
	}
	if p.ConfigPath != "" {
		cp := p.ConfigPath
		pi.ConfigPath = &cp
	}
	if p.MetricsAvailable {
		ma := p.MetricsAvailable
		pi.MetricsAvailable = &ma
	}
	if p.MetricsWarning != "" {
		w := p.MetricsWarning
		pi.MetricsWarning = &w
	}
	return pi
}
