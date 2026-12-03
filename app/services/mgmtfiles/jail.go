package mgmtfiles

import (
	"io/fs"
	"os"
	"strings"
)

// Jail wraps os.Root for a single absolute filesystem root. All access uses Root
// methods only.
type Jail struct {
	root *os.Root
	abs  string
}

// OpenJail opens a jail at absRoot.
func OpenJail(absRoot string) (*Jail, error) {
	absRoot = strings.TrimSpace(absRoot)
	if absRoot == "" {
		return nil, ErrRootsUnavailable
	}
	r, err := os.OpenRoot(absRoot)
	if err != nil {
		return nil, err
	}
	return &Jail{root: r, abs: absRoot}, nil
}

// Close releases the underlying root handle.
func (j *Jail) Close() error {
	if j == nil || j.root == nil {
		return nil
	}
	return j.root.Close()
}

// Abs returns the absolute jail root path.
func (j *Jail) Abs() string {
	if j == nil {
		return ""
	}
	return j.abs
}

// Root exposes the underlying os.Root for advanced callers.
func (j *Jail) Root() *os.Root {
	if j == nil {
		return nil
	}
	return j.root
}

// openName maps an empty relative path to "." for os.Root calls.
func openName(relPath string) string {
	if relPath == "" {
		return "."
	}
	return relPath
}

// RefuseSymlinkPath walks each path component with Lstat and refuses symlinks (403).
func (j *Jail) RefuseSymlinkPath(relPath string) error {
	if j == nil || j.root == nil {
		return ErrRootsUnavailable
	}
	segs := pathSegments(relPath)
	if len(segs) == 0 {
		return nil
	}
	acc := ""
	for _, seg := range segs {
		acc = joinRel(acc, seg)
		info, err := j.root.Lstat(openName(acc))
		if err != nil {
			if os.IsNotExist(err) {
				return ErrNotFound
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrForbidden
		}
	}
	return nil
}

// LstatEntry returns Lstat info for relPath after symlink refusal on the full path.
func (j *Jail) LstatEntry(relPath string) (fs.FileInfo, error) {
	if err := j.RefuseSymlinkPath(relPath); err != nil {
		return nil, err
	}
	info, err := j.root.Lstat(openName(relPath))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrForbidden
	}
	return info, nil
}

// OpenDir opens a directory for listing after path validation and symlink checks.
func (j *Jail) OpenDir(relPath string) (*os.File, error) {
	if err := j.RefuseSymlinkPath(relPath); err != nil {
		return nil, err
	}
	f, err := j.root.Open(openName(relPath))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	info, statErr := f.Stat()
	if statErr != nil {
		f.Close()
		return nil, statErr
	}
	if !info.IsDir() {
		f.Close()
		return nil, ErrNotFound
	}
	return f, nil
}

// ReadFileBytes reads a regular file after symlink refusal. Caller enforces size cap.
func (j *Jail) ReadFileBytes(relPath string) ([]byte, error) {
	info, err := j.LstatEntry(relPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrNotFound
	}
	data, err := j.root.ReadFile(openName(relPath))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return data, nil
}
