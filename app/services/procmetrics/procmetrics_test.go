package procmetrics_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/procmetrics"
	"github.com/stretchr/testify/require"
)

const testPID = 4242

func writeGlobalStat(t *testing.T, root string, cpuTotal uint64) {
	t.Helper()
	global := fmt.Sprintf("cpu  %d 0 0 0 0 0 0 0 0 0\nbtime 1700000000\n", cpuTotal)
	require.NoError(t, os.WriteFile(filepath.Join(root, "stat"), []byte(global), 0o644))
}

func writeProcFixture(t *testing.T, root string, pid int, statLine string, cpuTotal uint64) {
	t.Helper()
	pidDir := filepath.Join(root, fmt.Sprintf("%d", pid))
	require.NoError(t, os.MkdirAll(pidDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "stat"), []byte(statLine), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "environ"), []byte("SECRET=leak\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "cmdline"), []byte("caddy\x00run\x00"), 0o644))
	writeGlobalStat(t, root, cpuTotal)
}

func buildStatLine(pid, ppid int, state string, utime, stime uint64, threads int, starttime uint64, rssPages int64) string {
	return fmt.Sprintf(
		"%d (kcaddyd) %s %d 0 0 0 0 0 0 0 0 0 %d %d 0 0 0 0 %d 0 %d 5000000 %d 0 0 0 0 0 0 0\n",
		pid, state, ppid, utime, stime, threads, starttime, rssPages,
	)
}

func TestSample_BasicFields(t *testing.T) {
	root := t.TempDir()
	const (
		ppid       = 1
		utime      = 1000
		stime      = 500
		threads    = 4
		starttime  = 200
		rssPages   = 256
		cpuTotal   = 100000
		clockTicks = 100
	)
	line := buildStatLine(testPID, ppid, "R", utime, stime, threads, starttime, rssPages)
	writeProcFixture(t, root, testPID, line, cpuTotal)

	r := procmetrics.New(
		procmetrics.WithProcRoot(root),
		procmetrics.WithClockTicks(clockTicks),
	)
	m, err := r.Sample(testPID)
	require.NoError(t, err)
	require.Equal(t, ppid, m.PPID)
	require.Equal(t, "R", m.State)
	require.Equal(t, 0.0, m.CPUPercent)
	require.Equal(t, int64(rssPages*os.Getpagesize()), m.MemoryRSSBytes)
	require.Equal(t, threads, m.Threads)
	wantStart := time.Unix(1700000000, 0).UTC().Add(2 * time.Second)
	require.Equal(t, wantStart, m.StartedAt)
}

func TestSample_CPUPercentFromTwoReads(t *testing.T) {
	tests := []struct {
		name    string
		utime1  uint64
		stime1  uint64
		total1  uint64
		utime2  uint64
		stime2  uint64
		total2  uint64
		wantCPU float64
	}{
		{
			name:   "ten percent",
			utime1: 1000, stime1: 0, total1: 100000,
			utime2: 2000, stime2: 0, total2: 110000,
			wantCPU: 10.0,
		},
		{
			name:   "utime plus stime",
			utime1: 1000, stime1: 500, total1: 50000,
			utime2: 1500, stime2: 1000, total2: 55000,
			wantCPU: 20.0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			line1 := buildStatLine(testPID, 1, "S", tc.utime1, tc.stime1, 1, 100, 10)
			writeProcFixture(t, root, testPID, line1, tc.total1)

			r := procmetrics.New(procmetrics.WithProcRoot(root))
			_, err := r.Sample(testPID)
			require.NoError(t, err)

			line2 := buildStatLine(testPID, 1, "S", tc.utime2, tc.stime2, 1, 100, 10)
			require.NoError(t, os.WriteFile(filepath.Join(root, fmt.Sprintf("%d", testPID), "stat"), []byte(line2), 0o644))
			writeGlobalStat(t, root, tc.total2)

			m, err := r.Sample(testPID)
			require.NoError(t, err)
			require.InDelta(t, tc.wantCPU, m.CPUPercent, 0.0001)
		})
	}
}

func TestSample_StatOnlyNeverOpensEnvironOrCmdline(t *testing.T) {
	root := t.TempDir()
	line := buildStatLine(testPID, 1, "R", 10, 10, 1, 50, 8)
	writeProcFixture(t, root, testPID, line, 1000)

	var opened []string
	var mu sync.Mutex
	trackingOpen := func(path string) (*os.File, error) {
		mu.Lock()
		opened = append(opened, path)
		mu.Unlock()
		if strings.Contains(path, "/environ") || strings.Contains(path, "/cmdline") {
			return nil, errors.New("forbidden path opened")
		}
		return os.Open(path)
	}

	r := procmetrics.New(
		procmetrics.WithProcRoot(root),
		procmetrics.WithOpenFunc(trackingOpen),
	)
	_, err := r.Sample(testPID)
	require.NoError(t, err)

	for _, p := range opened {
		require.True(t, strings.HasSuffix(p, "/stat"), "unexpected open: %s", p)
	}
}

func TestSample_ErrMetricsUnavailable(t *testing.T) {
	root := t.TempDir()
	writeGlobalStat(t, root, 1)

	r := procmetrics.New(procmetrics.WithProcRoot(root))
	_, err := r.Sample(testPID)
	require.Error(t, err)
	require.ErrorIs(t, err, procmetrics.ErrMetricsUnavailable)

	var unavail *procmetrics.UnavailableError
	require.ErrorAs(t, err, &unavail)
	require.Contains(t, unavail.Reason, "pid")
}

func TestSample_ConcurrentSamePID(t *testing.T) {
	root := t.TempDir()
	line := buildStatLine(testPID, 1, "R", 100, 0, 2, 10, 4)
	writeProcFixture(t, root, testPID, line, 50000)

	r := procmetrics.New(procmetrics.WithProcRoot(root))
	const workers = 32
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_, err := r.Sample(testPID)
			require.NoError(t, err)
		}()
	}
	wg.Wait()
}

func TestSample_RejectsMalformedStat(t *testing.T) {
	root := t.TempDir()
	pidDir := filepath.Join(root, "99")
	require.NoError(t, os.MkdirAll(pidDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "stat"), []byte("99 (x) R\n"), 0o644))
	writeGlobalStat(t, root, 1)

	r := procmetrics.New(procmetrics.WithProcRoot(root))
	_, err := r.Sample(99)
	require.ErrorIs(t, err, procmetrics.ErrMetricsUnavailable)
}
