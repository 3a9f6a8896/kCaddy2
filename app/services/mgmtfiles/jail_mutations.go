package mgmtfiles

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// RefuseSymlinkParent walks existing parent components and refuses symlinks.
func (j *Jail) RefuseSymlinkParent(relPath string) error {
	relPath = normalizeRelPath(relPath)
	parent, _ := splitParentPath(relPath)
	if parent == "" {
		return nil
	}
	return j.RefuseSymlinkPath(parent)
}

// WriteFileAtomic writes data to relPath via temp file + rename within the jail.
func (j *Jail) WriteFileAtomic(relPath string, data []byte, mode os.FileMode) error {
	if j == nil || j.root == nil {
		return ErrRootsUnavailable
	}
	exists, err := j.EntryExists(relPath)
	if err != nil {
		return err
	}
	if exists {
		if _, err := j.LstatEntry(relPath); err != nil {
			return err
		}
	} else if err := j.RefuseSymlinkParent(relPath); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0o644
	}

	parent, _ := splitParentPath(relPath)
	tempName, err := j.tempNameIn(parent)
	if err != nil {
		return err
	}
	defer func() { _ = j.root.Remove(openName(tempName)) }()

	if err := j.root.WriteFile(openName(tempName), data, mode); err != nil {
		return err
	}
	if err := j.root.Rename(openName(tempName), openName(relPath)); err != nil {
		return err
	}
	return nil
}

// CreateEmptyFile creates a zero-length regular file at relPath.
func (j *Jail) CreateEmptyFile(relPath string) error {
	return j.WriteFileAtomic(relPath, nil, 0o644)
}

// MkdirEntry creates a single directory at relPath (not recursive).
func (j *Jail) MkdirEntry(relPath string) error {
	if j == nil || j.root == nil {
		return ErrRootsUnavailable
	}
	if err := j.RefuseSymlinkParent(relPath); err != nil {
		return err
	}
	if err := j.root.Mkdir(openName(relPath), 0o755); err != nil {
		if os.IsExist(err) {
			return ErrConflict
		}
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// EntryExists reports whether relPath exists within the jail.
func (j *Jail) EntryExists(relPath string) (bool, error) {
	_, err := j.LstatEntry(relPath)
	if err == nil {
		return true, nil
	}
	if err == ErrNotFound {
		return false, nil
	}
	return false, err
}

// RemoveEntry removes a file or empty directory.
func (j *Jail) RemoveEntry(relPath string) error {
	if j == nil || j.root == nil {
		return ErrRootsUnavailable
	}
	info, err := j.LstatEntry(relPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		entries, readErr := j.readDirNames(relPath)
		if readErr != nil {
			return readErr
		}
		if len(entries) > 0 {
			return ErrConflict
		}
	}
	if err := j.root.Remove(openName(relPath)); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return nil
}

// RenameEntry renames oldPath to newPath within the jail.
func (j *Jail) RenameEntry(oldPath, newPath string) error {
	if j == nil || j.root == nil {
		return ErrRootsUnavailable
	}
	if err := j.RefuseSymlinkPath(oldPath); err != nil {
		return err
	}
	if err := j.RefuseSymlinkParent(newPath); err != nil {
		return err
	}
	exists, err := j.EntryExists(newPath)
	if err != nil {
		return err
	}
	if exists {
		return ErrConflict
	}
	if err := j.root.Rename(openName(oldPath), openName(newPath)); err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// CopyEntry duplicates src to dst recursively (file or directory).
func (j *Jail) CopyEntry(src, dst string) error {
	if j == nil || j.root == nil {
		return ErrRootsUnavailable
	}
	info, err := j.LstatEntry(src)
	if err != nil {
		return err
	}
	exists, err := j.EntryExists(dst)
	if err != nil {
		return err
	}
	if exists {
		return ErrConflict
	}
	if info.IsDir() {
		return j.copyDir(src, dst)
	}
	data, err := j.ReadFileBytes(src)
	if err != nil {
		return err
	}
	return j.WriteFileAtomic(dst, data, info.Mode())
}

func (j *Jail) copyDir(src, dst string) error {
	if err := j.root.Mkdir(openName(dst), 0o755); err != nil {
		if os.IsExist(err) {
			return ErrConflict
		}
		return err
	}
	dir, err := j.OpenDir(src)
	if err != nil {
		return err
	}
	defer dir.Close()

	for {
		batch, readErr := dir.ReadDir(256)
		for _, ent := range batch {
			childSrc := joinRel(src, ent.Name())
			childDst := joinRel(dst, ent.Name())
			if ent.IsDir() {
				if err := j.copyDir(childSrc, childDst); err != nil {
					return err
				}
				continue
			}
			if err := j.copyFile(childSrc, childDst); err != nil {
				return err
			}
		}
		if readErr == io.EOF || len(batch) == 0 {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	return nil
}

func (j *Jail) copyFile(src, dst string) error {
	info, err := j.LstatEntry(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrForbidden
	}
	data, err := j.ReadFileBytes(src)
	if err != nil {
		return err
	}
	return j.WriteFileAtomic(dst, data, info.Mode())
}

func (j *Jail) readDirNames(relPath string) ([]string, error) {
	dir, err := j.OpenDir(relPath)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var names []string
	for {
		batch, readErr := dir.ReadDir(256)
		for _, ent := range batch {
			names = append(names, ent.Name())
		}
		if readErr == io.EOF || len(batch) == 0 {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
	}
	return names, nil
}

func (j *Jail) tempNameIn(parent string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("mgmtfiles: temp name: %w", err)
	}
	name := ".kcaddy_build_" + hex.EncodeToString(b[:])
	if parent == "" {
		return name, nil
	}
	return joinRel(parent, name), nil
}

func splitParentPath(relPath string) (parent, base string) {
	relPath = normalizeRelPath(relPath)
	if relPath == "" {
		return "", ""
	}
	segs := pathSegments(relPath)
	if len(segs) == 0 {
		return "", ""
	}
	if len(segs) == 1 {
		return "", segs[0]
	}
	parent = joinPathSegments(segs[:len(segs)-1])
	base = segs[len(segs)-1]
	return parent, base
}

func joinPathSegments(segs []string) string {
	if len(segs) == 0 {
		return ""
	}
	out := segs[0]
	for _, s := range segs[1:] {
		out = joinRel(out, s)
	}
	return out
}

// ensureDirExists verifies parent directory exists for a file path.
func (j *Jail) ensureParentDir(relPath string) error {
	parent, _ := splitParentPath(relPath)
	if parent == "" {
		return nil
	}
	info, err := j.LstatEntry(parent)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return ErrNotFound
	}
	return nil
}

// statOrMissing returns file info or nil if not found (for write-create policy).
func (j *Jail) statOrMissing(relPath string) (fs.FileInfo, error) {
	info, err := j.LstatEntry(relPath)
	if err == ErrNotFound {
		return nil, nil
	}
	return info, err
}
