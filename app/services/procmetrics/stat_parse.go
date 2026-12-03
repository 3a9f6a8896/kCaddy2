package procmetrics

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type parsedStat struct {
	ppid       int
	state      string
	utime      uint64
	stime      uint64
	numThreads int
	starttime  uint64
	rssPages   int64
}

func parseProcStat(data []byte) (parsedStat, error) {
	s := strings.TrimSpace(string(data))
	closeParen := strings.LastIndex(s, ")")
	if closeParen < 0 {
		return parsedStat{}, fmt.Errorf("invalid /proc stat: missing comm field")
	}
	fields := strings.Fields(s[closeParen+1:])
	const minFields = 22 // through rss (field 24, index 21)
	if len(fields) < minFields {
		return parsedStat{}, fmt.Errorf("invalid /proc stat: expected at least %d fields, got %d", minFields, len(fields))
	}

	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return parsedStat{}, fmt.Errorf("parse ppid: %w", err)
	}
	utime, err := strconv.ParseUint(fields[11], 10, 64)
	if err != nil {
		return parsedStat{}, fmt.Errorf("parse utime: %w", err)
	}
	stime, err := strconv.ParseUint(fields[12], 10, 64)
	if err != nil {
		return parsedStat{}, fmt.Errorf("parse stime: %w", err)
	}
	numThreads, err := strconv.Atoi(fields[17])
	if err != nil {
		return parsedStat{}, fmt.Errorf("parse num_threads: %w", err)
	}
	starttime, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return parsedStat{}, fmt.Errorf("parse starttime: %w", err)
	}
	rssPages, err := strconv.ParseInt(fields[21], 10, 64)
	if err != nil {
		return parsedStat{}, fmt.Errorf("parse rss: %w", err)
	}

	return parsedStat{
		ppid:       ppid,
		state:      fields[0],
		utime:      utime,
		stime:      stime,
		numThreads: numThreads,
		starttime:  starttime,
		rssPages:   rssPages,
	}, nil
}

func parseCPUTotal(data []byte) (uint64, error) {
	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, fmt.Errorf("invalid /proc/stat cpu line")
		}
		var total uint64
		for i := 1; i < len(fields); i++ {
			v, err := strconv.ParseUint(fields[i], 10, 64)
			if err != nil {
				return 0, fmt.Errorf("parse cpu field %d: %w", i, err)
			}
			total += v
		}
		return total, nil
	}
	return 0, fmt.Errorf("cpu line not found in /proc/stat")
}

func parseBootTime(data []byte) (time.Time, error) {
	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.HasPrefix(line, "btime ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return time.Time{}, fmt.Errorf("invalid btime line")
		}
		sec, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return time.Time{}, fmt.Errorf("parse btime: %w", err)
		}
		return time.Unix(sec, 0).UTC(), nil
	}
	return time.Time{}, fmt.Errorf("btime not found in /proc/stat")
}

func startedAt(boot time.Time, starttime uint64, clockTicks int64) time.Time {
	if clockTicks <= 0 {
		clockTicks = 100
	}
	secs := float64(starttime) / float64(clockTicks)
	return boot.Add(time.Duration(secs * float64(time.Second))).UTC()
}
