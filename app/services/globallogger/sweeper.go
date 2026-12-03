package globallogger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SweepOptions configures retain_days cleanup under global-logger/.
type SweepOptions struct {
	LogDir     string
	RetainDays int
	// Now overrides time.Now for tests; zero → time.Now().
	Now time.Time
}

// SweepStats summarizes one SweepOnce pass.
type SweepStats struct {
	Scanned int
	Removed int
	Kept    int
}

// SweepOnce unlinks files under LogDir whose mtime is older than RetainDays,
// including rotated siblings (*.jsonl.*). RetainDays <= 0 skips deletion.
func SweepOnce(opts SweepOptions) (SweepStats, error) {
	var stats SweepStats
	if strings.TrimSpace(opts.LogDir) == "" {
		return stats, nil
	}
	if opts.RetainDays <= 0 {
		return stats, nil
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	cutoff := now.Add(-time.Duration(opts.RetainDays) * 24 * time.Hour)

	entries, err := os.ReadDir(opts.LogDir)
	if err != nil {
		if os.IsNotExist(err) {
			return stats, nil
		}
		return stats, fmt.Errorf("globallogger: sweep list %q: %w", opts.LogDir, err)
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !isRetainedLogName(name) {
			continue
		}
		stats.Scanned++
		path := filepath.Join(opts.LogDir, name)
		fi, err := ent.Info()
		if err != nil {
			continue
		}
		if fi.ModTime().After(cutoff) || fi.ModTime().Equal(cutoff) {
			stats.Kept++
			continue
		}
		if err := os.Remove(path); err != nil {
			if !os.IsNotExist(err) {
				continue
			}
		} else {
			stats.Removed++
		}
	}
	return stats, nil
}

func isRetainedLogName(name string) bool {
	// Active audit/hit: *.jsonl ; rotated: *.jsonl.* (logrotate).
	if strings.HasSuffix(name, ".jsonl") {
		return true
	}
	if strings.Contains(name, ".jsonl.") {
		return true
	}
	return false
}
