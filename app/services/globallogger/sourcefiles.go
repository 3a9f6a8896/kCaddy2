package globallogger

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// MaxSourceFileScanEntries caps directory entries scanned per CountSourceFiles
	// call so a pathological directory cannot DoS the list endpoint.
	MaxSourceFileScanEntries = 200_000

	// MaxSourceFileScanDuration caps wall-clock time spent scanning per call
	//. Caps stop counting early with a best-effort partial result;
	// they never turn into an error.
	MaxSourceFileScanDuration = 2 * time.Second

	// sourceFileScanBatch is the ReadDir batch size used while scanning, so the
	// entry/time caps can take effect mid-directory instead of only after a
	// single unbounded os.ReadDir call.
	sourceFileScanBatch = 512
)

// SourceFiles is directory-scoped audit/waf source-file counts + metadata
// (OpenAPI MgmtLogSourceFiles).
type SourceFiles struct {
	Audit           int32
	Waf             int32
	Total           int32
	DirectoryExists bool
	ScannedAt       time.Time
	AuditBytes      int64
	WafBytes        int64
	NewestMtime     *time.Time
	OldestMtime     *time.Time
}

// CountSourceFiles scans logDir (the resolved …/global-logger directory)
// non-recursively, counting audit files (*.jsonl excluding *.waf.jsonl)
// separately from waf/CRS files (*.waf.jsonl); a file is never double-counted
// into both buckets. Lstat is used per entry so symlinks are never followed —
// only regular files are counted. A missing or unreadable
// directory yields all-zero counts with DirectoryExists=false; this is not an
// error, so a count failure can never fail the list page. The scan is capped
// on both entry count (MaxSourceFileScanEntries) and wall-clock time
// (MaxSourceFileScanDuration); if a cap is hit, counting stops early and the
// best-effort partial totals gathered so far are returned.
func CountSourceFiles(logDir string) *SourceFiles {
	result := &SourceFiles{ScannedAt: time.Now().UTC()}

	logDir = strings.TrimSpace(logDir)
	if logDir == "" {
		return result
	}

	dir, err := os.Open(logDir)
	if err != nil {
		return result // missing/unreadable -> zeros, DirectoryExists=false
	}
	defer dir.Close()

	if fi, statErr := dir.Stat(); statErr != nil || !fi.IsDir() {
		return result
	}
	result.DirectoryExists = true

	deadline := time.Now().Add(MaxSourceFileScanDuration)
	scanned := 0

	for {
		if scanned >= MaxSourceFileScanEntries || time.Now().After(deadline) {
			break
		}
		entries, readErr := dir.ReadDir(sourceFileScanBatch)
		for _, entry := range entries {
			scanned++
			name := entry.Name()
			if !strings.HasSuffix(name, ".jsonl") {
				continue
			}
			// Lstat (not Stat): never follow symlinks into the count.
			info, lstatErr := os.Lstat(filepath.Join(logDir, name))
			if lstatErr != nil || !info.Mode().IsRegular() {
				continue
			}
			_, stream := siteAndStreamFromFilename(name)
			size := info.Size()
			mtime := info.ModTime().UTC()
			if stream == StreamWAF {
				result.Waf++
				result.WafBytes += size
			} else {
				result.Audit++
				result.AuditBytes += size
			}
			if result.NewestMtime == nil || mtime.After(*result.NewestMtime) {
				m := mtime
				result.NewestMtime = &m
			}
			if result.OldestMtime == nil || mtime.Before(*result.OldestMtime) {
				m := mtime
				result.OldestMtime = &m
			}
		}
		if readErr != nil || len(entries) < sourceFileScanBatch {
			break // io.EOF (dir exhausted) or terminal read error — keep partial counts
		}
	}
	result.Total = result.Audit + result.Waf
	return result
}
