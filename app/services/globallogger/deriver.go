package globallogger

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// DeriveOptions configures one CRS hit derive pass over global-logger/.
type DeriveOptions struct {
	// LogDir is the …/global-logger directory containing *.jsonl audit files.
	LogDir string
	// CursorDir holds {sitename}.offset cursor files.
	CursorDir string
	// SiteFilter, when non-empty, only processes that sitename's audit file.
	SiteFilter string
}

// DeriveStats summarizes one DeriveOnce pass.
type DeriveStats struct {
	FilesScanned   int
	LinesRead      int
	HitsAppended   int
	SkippedCorrupt int
}

// DeriveOnce tails each audit JSONL (inode-aware), appending WafHit lines for
// transactions with matched-rule metadata. Idempotent via cursor files.
// Does not create .waf.jsonl until at least one hit is written.
func DeriveOnce(opts DeriveOptions) (DeriveStats, error) {
	var stats DeriveStats
	if strings.TrimSpace(opts.LogDir) == "" {
		return stats, nil
	}
	cursorDir := opts.CursorDir
	if cursorDir == "" {
		var err error
		cursorDir, err = ResolveCursorDir()
		if err != nil {
			return stats, err
		}
	}
	entries, err := os.ReadDir(opts.LogDir)
	if err != nil {
		if os.IsNotExist(err) {
			return stats, nil
		}
		return stats, fmt.Errorf("globallogger: list %q: %w", opts.LogDir, err)
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !isAuditJSONL(name) {
			continue
		}
		site, _ := siteAndStreamFromFilename(name)
		if opts.SiteFilter != "" && site != opts.SiteFilter {
			continue
		}
		stats.FilesScanned++
		s, err := deriveFile(opts.LogDir, cursorDir, site, name)
		stats.LinesRead += s.LinesRead
		stats.HitsAppended += s.HitsAppended
		stats.SkippedCorrupt += s.SkippedCorrupt
		if err != nil {
			// Per-file errors must not crash the daemon job loop.
			continue
		}
	}
	return stats, nil
}

func isAuditJSONL(name string) bool {
	if !strings.HasSuffix(name, ".jsonl") {
		return false
	}
	// Exclude hit stream and rotated siblings (*.jsonl.1, *.jsonl.20240101, …).
	base := strings.TrimSuffix(name, ".jsonl")
	if strings.HasSuffix(base, ".waf") {
		return false
	}
	// Rotated names look like foo.jsonl.1 — HasSuffix ".jsonl" is false for those.
	return true
}

func deriveFile(logDir, cursorDir, site, auditBase string) (DeriveStats, error) {
	var stats DeriveStats
	auditPath := filepath.Join(logDir, auditBase)
	fi, err := os.Stat(auditPath)
	if err != nil {
		if os.IsNotExist(err) {
			return stats, nil
		}
		return stats, err
	}
	inode := fileInode(fi)
	cur := loadCursor(cursorDir, site)
	if cur.Inode != 0 && inode != 0 && cur.Inode != inode {
		cur.Offset = 0
	}
	if fi.Size() < cur.Offset {
		// Truncate / copytruncate shrink.
		cur.Offset = 0
	}
	cur.Inode = inode

	f, err := os.Open(auditPath)
	if err != nil {
		return stats, err
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Seek(cur.Offset, io.SeekStart); err != nil {
		return stats, err
	}

	br := bufio.NewReader(f)
	pos := cur.Offset
	var waf *os.File
	defer func() {
		if waf != nil {
			_ = waf.Close()
		}
	}()

	for {
		line, err := br.ReadBytes('\n')
		if err != nil && err != io.EOF {
			_ = saveCursor(cursorDir, site, FileCursor{Inode: inode, Offset: pos})
			return stats, err
		}
		if err == io.EOF {
			// Partial last line: leave cursor at start of fragment; reopen next tick.
			break
		}
		lineStart := pos
		pos += int64(len(line))
		trim := bytes.TrimSpace(line)
		if len(trim) == 0 {
			continue
		}
		stats.LinesRead++
		row, parseErr := parseLine(StreamAudit, trim)
		if parseErr != nil {
			stats.SkippedCorrupt++
			continue
		}
		if len(row.Matched) == 0 {
			continue
		}
		if waf == nil {
			wafPath := filepath.Join(logDir, site+".waf.jsonl")
			waf, err = os.OpenFile(wafPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
			if err != nil {
				_ = saveCursor(cursorDir, site, FileCursor{Inode: inode, Offset: lineStart})
				return stats, err
			}
		}
		for _, mr := range row.Matched {
			hit := wafHitFromParsed(site, lineStart, row, mr)
			enc, encErr := encodeWafHitLine(hit)
			if encErr != nil {
				stats.SkippedCorrupt++
				continue
			}
			if _, wErr := waf.Write(enc); wErr != nil {
				_ = saveCursor(cursorDir, site, FileCursor{Inode: inode, Offset: lineStart})
				return stats, wErr
			}
			stats.HitsAppended++
		}
	}

	if err := saveCursor(cursorDir, site, FileCursor{Inode: inode, Offset: pos}); err != nil {
		return stats, err
	}
	return stats, nil
}
