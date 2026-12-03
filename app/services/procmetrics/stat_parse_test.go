package procmetrics

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseProcStat(t *testing.T) {
	line := []byte("4242 (kcaddyd) R 1 0 0 0 0 0 0 0 0 0 1000 500 0 0 0 0 4 0 200 5000000 256 0\n")
	got, err := parseProcStat(line)
	require.NoError(t, err)
	require.Equal(t, 1, got.ppid)
	require.Equal(t, "R", got.state)
	require.Equal(t, uint64(1000), got.utime)
	require.Equal(t, uint64(500), got.stime)
	require.Equal(t, 4, got.numThreads)
	require.Equal(t, uint64(200), got.starttime)
	require.Equal(t, int64(256), got.rssPages)
}

func TestParseCPUTotalAndBootTime(t *testing.T) {
	data := []byte("cpu  100 20 30 40 5 0 0 0 0 0\nctxt 1\nbtime 1700000000\n")
	total, err := parseCPUTotal(data)
	require.NoError(t, err)
	require.Equal(t, uint64(195), total)

	boot, err := parseBootTime(data)
	require.NoError(t, err)
	require.Equal(t, time.Unix(1700000000, 0).UTC(), boot)
}

func TestStartedAt(t *testing.T) {
	boot := time.Unix(1700000000, 0).UTC()
	got := startedAt(boot, 200, 100)
	require.Equal(t, boot.Add(2*time.Second), got)
}
