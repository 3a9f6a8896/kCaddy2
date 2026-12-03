// Package procmetrics reads Linux /proc process metrics for operator dashboards.
// Only /proc/<pid>/stat and /proc/stat are accessed — never environ or cmdline (R3/P3).
package procmetrics

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Metrics holds sampled process resource usage.
type Metrics struct {
	PPID           int
	State          string
	CPUPercent     float64
	MemoryRSSBytes int64
	Threads        int
	StartedAt      time.Time
}

type pidSnapshot struct {
	procJiffies  uint64
	totalJiffies uint64
}

// Reader samples process metrics from a configurable proc filesystem root.
type Reader struct {
	procRoot   string
	clockTicks int64
	pageSize   int

	mu        sync.Mutex
	snapshots map[int]pidSnapshot

	open fileOpener
}

type fileOpener func(path string) (*os.File, error)

// Option configures a Reader.
type Option func(*Reader)

// WithProcRoot sets the proc filesystem root (default "/proc"). Tests point this at a fixture tree.
func WithProcRoot(root string) Option {
	return func(r *Reader) {
		r.procRoot = root
	}
}

// WithOpenFunc overrides file open (tests only).
func WithOpenFunc(fn func(path string) (*os.File, error)) Option {
	return func(r *Reader) {
		if fn != nil {
			r.open = fn
		}
	}
}

// WithClockTicks overrides jiffies-per-second (tests only).
func WithClockTicks(ticks int64) Option {
	return func(r *Reader) {
		if ticks > 0 {
			r.clockTicks = ticks
		}
	}
}

const defaultClockTicks = 100

// New returns a Reader that samples from /proc (or WithProcRoot override).
func New(opts ...Option) *Reader {
	r := &Reader{
		procRoot:   "/proc",
		snapshots:  make(map[int]pidSnapshot),
		open:       os.Open,
		pageSize:   os.Getpagesize(),
		clockTicks: defaultClockTicks,
	}
	for _, opt := range opts {
		opt(r)
	}
	if r.clockTicks <= 0 {
		r.clockTicks = defaultClockTicks
	}
	if r.pageSize <= 0 {
		r.pageSize = 4096
	}
	return r
}

// Sample returns current metrics for pid. CPU percent uses the delta since the previous
// Sample for the same pid (mutex-guarded). The first sample returns CPUPercent 0.
func (r *Reader) Sample(pid int) (Metrics, error) {
	if pid <= 0 {
		return Metrics{}, newUnavailable("invalid process id")
	}

	statPath := filepath.Join(r.procRoot, fmt.Sprintf("%d", pid), "stat")
	statData, err := readFile(r.open, statPath)
	if err != nil {
		return Metrics{}, newUnavailable(fmt.Sprintf("cannot read process stat for pid %d", pid))
	}

	globalStatPath := filepath.Join(r.procRoot, "stat")
	globalData, err := readFile(r.open, globalStatPath)
	if err != nil {
		return Metrics{}, newUnavailable("cannot read system cpu statistics")
	}

	parsed, err := parseProcStat(statData)
	if err != nil {
		return Metrics{}, newUnavailable("process stat format is unreadable")
	}

	totalJiffies, err := parseCPUTotal(globalData)
	if err != nil {
		return Metrics{}, newUnavailable("system cpu statistics are unreadable")
	}

	boot, err := parseBootTime(globalData)
	if err != nil {
		return Metrics{}, newUnavailable("system boot time is unreadable")
	}

	procJiffies := parsed.utime + parsed.stime
	cpuPercent := r.storeCPUDelta(pid, procJiffies, totalJiffies)

	return Metrics{
		PPID:           parsed.ppid,
		State:          parsed.state,
		CPUPercent:     cpuPercent,
		MemoryRSSBytes: parsed.rssPages * int64(r.pageSize),
		Threads:        parsed.numThreads,
		StartedAt:      startedAt(boot, parsed.starttime, r.clockTicks),
	}, nil
}

func (r *Reader) storeCPUDelta(pid int, procJiffies, totalJiffies uint64) float64 {
	r.mu.Lock()
	defer r.mu.Unlock()

	prev, ok := r.snapshots[pid]
	r.snapshots[pid] = pidSnapshot{procJiffies: procJiffies, totalJiffies: totalJiffies}
	if !ok {
		return 0
	}

	procDelta := int64(procJiffies) - int64(prev.procJiffies)
	totalDelta := int64(totalJiffies) - int64(prev.totalJiffies)
	if procDelta < 0 || totalDelta <= 0 {
		return 0
	}
	return 100 * float64(procDelta) / float64(totalDelta)
}

func readFile(open fileOpener, path string) ([]byte, error) {
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
