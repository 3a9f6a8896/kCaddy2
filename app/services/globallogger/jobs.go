package globallogger

import (
	"context"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"go.uber.org/zap"
)

const (
	defaultDeriveInterval = 2 * time.Second
	defaultSweepInterval  = time.Hour
)

// DaemonJobsOptions wires CRS hit deriver + retain_days sweeper into kcaddyd.
type DaemonJobsOptions struct {
	// ConfigPath is the kcaddy.yaml path (re-read each tick).
	ConfigPath string
	Logger     *zap.Logger
	// DeriveEvery defaults to 2s; SweepEvery defaults to 1h.
	DeriveEvery time.Duration
	SweepEvery  time.Duration
	// CursorDir overrides ResolveCursorDir (tests).
	CursorDir string
	// LogDir overrides document/env resolution (tests).
	LogDir string
}

// RunDaemonJobs runs retain_days sweep at start + periodically, and when
// coraza.crs_enabled the CRS hit deriver ticker. Blocks until ctx cancel.
// Never panics; per-tick errors are logged and skipped (independent loops).
func RunDaemonJobs(ctx context.Context, opts DaemonJobsOptions) {
	log := opts.Logger
	if log == nil {
		log = zap.NewNop()
	}
	deriveEvery := opts.DeriveEvery
	if deriveEvery <= 0 {
		deriveEvery = defaultDeriveInterval
	}
	sweepEvery := opts.SweepEvery
	if sweepEvery <= 0 {
		sweepEvery = defaultSweepInterval
	}

	runSweep := func() {
		logDir, retain, ok := resolveJobParams(opts)
		if !ok || logDir == "" {
			return
		}
		stats, err := SweepOnce(SweepOptions{LogDir: logDir, RetainDays: retain})
		if err != nil {
			log.Warn("global-logger sweeper failed", zap.Error(err))
			return
		}
		if stats.Removed > 0 {
			log.Info("global-logger sweeper removed aged files",
				zap.Int("removed", stats.Removed),
				zap.Int("kept", stats.Kept),
				zap.Int("retain_days", retain),
			)
		}
	}

	runDerive := func() {
		logDir, _, ok := resolveJobParams(opts)
		if !ok || logDir == "" {
			return
		}
		_, crs := loadCorazaFlags(opts.ConfigPath)
		if !crs {
			return
		}
		cursorDir := opts.CursorDir
		if cursorDir == "" {
			var err error
			cursorDir, err = ResolveCursorDir()
			if err != nil {
				log.Warn("global-logger cursor dir", zap.Error(err))
				return
			}
		}
		stats, err := DeriveOnce(DeriveOptions{LogDir: logDir, CursorDir: cursorDir})
		if err != nil {
			log.Warn("global-logger deriver failed", zap.Error(err))
			return
		}
		if stats.HitsAppended > 0 {
			log.Debug("global-logger deriver appended hits",
				zap.Int("hits", stats.HitsAppended),
				zap.Int("corrupt", stats.SkippedCorrupt),
			)
		}
	}

	// Sweep + derive once at daemon start (Accepted Design).
	runSweep()
	runDerive()

	deriveTick := time.NewTicker(deriveEvery)
	sweepTick := time.NewTicker(sweepEvery)
	defer deriveTick.Stop()
	defer sweepTick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-deriveTick.C:
			runDerive()
		case <-sweepTick.C:
			runSweep()
		}
	}
}

func resolveJobParams(opts DaemonJobsOptions) (logDir string, retainDays int, ok bool) {
	if opts.LogDir != "" {
		logDir = opts.LogDir
	}
	doc, err := LoadRedirectorDocument(opts.ConfigPath)
	if err != nil {
		return logDir, caddyconfig.DefaultCorazaRetainDays, logDir != ""
	}
	if logDir == "" {
		logDir = ResolveGlobalLoggerDir(opts.ConfigPath, doc)
	}
	cfg := caddyconfig.DefaultCorazaConfig()
	if doc != nil && doc.Coraza != nil {
		cfg = *doc.Coraza
	}
	retainDays = cfg.Rotation.RetainDays
	if retainDays <= 0 {
		retainDays = caddyconfig.DefaultCorazaRetainDays
	}
	return logDir, retainDays, true
}

func loadCorazaFlags(configPath string) (*caddyconfig.Document, bool) {
	doc, err := LoadRedirectorDocument(configPath)
	if err != nil || doc == nil {
		return doc, false
	}
	if doc.Coraza == nil {
		return doc, false
	}
	return doc, doc.Coraza.CRSEnabled
}
