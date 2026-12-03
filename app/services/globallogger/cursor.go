package globallogger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	// CursorDirName is under $XDG_STATE_HOME/kcaddy.
	CursorDirName = "global-logger-cursors"

	// EnvCursorDir overrides the cursor directory (absolute).
	EnvCursorDir = "KCADDY_GLOBAL_LOGGER_CURSOR_DIR"
)

// FileCursor tracks last-read byte offset + inode for copytruncate/rotate.
type FileCursor struct {
	Inode  uint64 `json:"inode"`
	Offset int64  `json:"offset"`
}

// ResolveCursorDir resolves `$XDG_STATE_HOME/kcaddy/global-logger-cursors`
// (or $KCADDY_GLOBAL_LOGGER_CURSOR_DIR). Parent is created 0700.
func ResolveCursorDir() (string, error) {
	if p := strings.TrimSpace(os.Getenv(EnvCursorDir)); p != "" {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return "", fmt.Errorf("globallogger: create cursor dir: %w", err)
		}
		return p, nil
	}
	opsPath, err := resolveStateDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(opsPath, CursorDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("globallogger: create cursor dir %q: %w", dir, err)
	}
	return dir, nil
}

func resolveStateDir() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("globallogger: resolve home dir: %w", err)
		}
		base = filepath.Join(home, ".local", "state")
	}
	dir := filepath.Join(base, "kcaddy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("globallogger: create state dir %q: %w", dir, err)
	}
	return dir, nil
}

func cursorPath(cursorDir, sitename string) string {
	safe := strings.ReplaceAll(sitename, string(os.PathSeparator), "_")
	if safe == "" {
		safe = "unknown"
	}
	return filepath.Join(cursorDir, safe+".offset")
}

func loadCursor(cursorDir, sitename string) FileCursor {
	data, err := os.ReadFile(cursorPath(cursorDir, sitename))
	if err != nil {
		return FileCursor{}
	}
	var c FileCursor
	if err := json.Unmarshal(data, &c); err != nil {
		return FileCursor{}
	}
	if c.Offset < 0 {
		c.Offset = 0
	}
	return c
}

func saveCursor(cursorDir, sitename string, c FileCursor) error {
	if err := os.MkdirAll(cursorDir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	path := cursorPath(cursorDir, sitename)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func fileInode(fi os.FileInfo) uint64 {
	if fi == nil {
		return 0
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Ino
	}
	return 0
}

// FileInode returns the inode of fi (0 when unavailable).
func FileInode(fi os.FileInfo) uint64 {
	return fileInode(fi)
}
