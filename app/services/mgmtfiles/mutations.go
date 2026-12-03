package mgmtfiles

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/3a9f6a8896/kcaddy2/app/contract"
)

// Write atomically replaces file content at path within root.
func (s *Service) Write(ctx MutationCtx, root contract.MgmtFileRootId, path string, encoding contract.MgmtFileContentEncoding, content string) (*contract.FsEntry, error) {
	ctx.Op = "write"
	path = normalizeRelPath(path)
	if path == "" {
		return nil, ErrBadPath
	}
	if err := ValidateRelPath(path); err != nil {
		return nil, err
	}
	data, err := decodeWriteContent(encoding, content)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxContentBytes {
		return nil, ErrPayloadTooLarge
	}
	if err := s.checkMutation(ctx, string(root), path, int64(len(data))); err != nil {
		return nil, err
	}

	guard := s.registry.Guard()
	if guard.IsWriteForbidden(root, path) {
		s.auditError(ctx, string(root), path, int64(len(data)), ErrForbidden)
		return nil, ErrForbidden
	}

	jail, err := s.registry.OpenJail(root)
	if err != nil {
		s.auditError(ctx, string(root), path, int64(len(data)), err)
		return nil, err
	}
	defer jail.Close()

	existing, err := jail.statOrMissing(path)
	if err != nil {
		s.auditError(ctx, string(root), path, int64(len(data)), err)
		return nil, err
	}
	if existing == nil {
		s.auditError(ctx, string(root), path, int64(len(data)), ErrNotFound)
		return nil, ErrNotFound
	}
	if !existing.Mode().IsRegular() {
		s.auditError(ctx, string(root), path, int64(len(data)), ErrNotFound)
		return nil, ErrNotFound
	}

	if err := jail.WriteFileAtomic(path, data, existing.Mode()); err != nil {
		s.auditError(ctx, string(root), path, int64(len(data)), err)
		return nil, err
	}
	entry, err := buildFsEntry(jail, guard, root, path, filepath.Base(path))
	if err != nil {
		s.auditError(ctx, string(root), path, int64(len(data)), err)
		return nil, err
	}
	s.auditSuccess(ctx, string(root), path, int64(len(data)))
	return &entry, nil
}

// Create creates a new empty file or directory at path.
func (s *Service) Create(ctx MutationCtx, root contract.MgmtFileRootId, path string, kind contract.FsEntryKind) (*contract.FsEntry, error) {
	ctx.Op = "create"
	path = normalizeRelPath(path)
	if path == "" {
		return nil, ErrBadPath
	}
	if err := ValidateRelPath(path); err != nil {
		return nil, err
	}
	if err := s.checkMutation(ctx, string(root), path, 0); err != nil {
		return nil, err
	}

	guard := s.registry.Guard()
	if guard.IsWriteForbidden(root, path) || guard.IsProtected(root, path) {
		s.auditError(ctx, string(root), path, 0, ErrForbidden)
		return nil, ErrForbidden
	}

	jail, err := s.registry.OpenJail(root)
	if err != nil {
		s.auditError(ctx, string(root), path, 0, err)
		return nil, err
	}
	defer jail.Close()

	exists, err := jail.EntryExists(path)
	if err != nil {
		s.auditError(ctx, string(root), path, 0, err)
		return nil, err
	}
	if exists {
		s.auditError(ctx, string(root), path, 0, ErrConflict)
		return nil, ErrConflict
	}
	if err := jail.ensureParentDir(path); err != nil {
		s.auditError(ctx, string(root), path, 0, err)
		return nil, err
	}

	switch kind {
	case contract.Dir:
		if err := jail.MkdirEntry(path); err != nil {
			s.auditError(ctx, string(root), path, 0, err)
			return nil, err
		}
	case contract.File:
		if err := jail.CreateEmptyFile(path); err != nil {
			s.auditError(ctx, string(root), path, 0, err)
			return nil, err
		}
	default:
		return nil, ErrBadPath
	}

	entry, err := buildFsEntry(jail, guard, root, path, filepath.Base(path))
	if err != nil {
		s.auditError(ctx, string(root), path, 0, err)
		return nil, err
	}
	s.auditSuccess(ctx, string(root), path, 0)
	return &entry, nil
}

// Upload stores a single file under dirPath using filename as the basename.
func (s *Service) Upload(ctx MutationCtx, root contract.MgmtFileRootId, dirPath, filename string, data []byte) (*contract.FsEntry, error) {
	ctx.Op = "upload"
	dirPath = normalizeRelPath(dirPath)
	filename = strings.TrimSpace(filename)
	if filename == "" || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		return nil, ErrBadPath
	}
	if err := ValidateRelPath(filename); err != nil {
		return nil, ErrBadPath
	}
	if dirPath != "" {
		if err := ValidateRelPath(dirPath); err != nil {
			return nil, err
		}
	}
	if len(data) > MaxContentBytes {
		return nil, ErrPayloadTooLarge
	}

	target := joinRel(dirPath, filename)
	if err := s.checkMutation(ctx, string(root), target, int64(len(data))); err != nil {
		return nil, err
	}

	guard := s.registry.Guard()
	if guard.IsWriteForbidden(root, target) {
		s.auditError(ctx, string(root), target, int64(len(data)), ErrForbidden)
		return nil, ErrForbidden
	}

	jail, err := s.registry.OpenJail(root)
	if err != nil {
		s.auditError(ctx, string(root), target, int64(len(data)), err)
		return nil, err
	}
	defer jail.Close()

	if dirPath != "" {
		if err := jail.ensureParentDir(target); err != nil {
			s.auditError(ctx, string(root), target, int64(len(data)), err)
			return nil, err
		}
	}
	exists, err := jail.EntryExists(target)
	if err != nil {
		s.auditError(ctx, string(root), target, int64(len(data)), err)
		return nil, err
	}
	if exists {
		s.auditError(ctx, string(root), target, int64(len(data)), ErrConflict)
		return nil, ErrConflict
	}

	if err := jail.WriteFileAtomic(target, data, 0o644); err != nil {
		s.auditError(ctx, string(root), target, int64(len(data)), err)
		return nil, err
	}
	entry, err := buildFsEntry(jail, guard, root, target, filename)
	if err != nil {
		s.auditError(ctx, string(root), target, int64(len(data)), err)
		return nil, err
	}
	s.auditSuccess(ctx, string(root), target, int64(len(data)))
	return &entry, nil
}

// Duplicate copies sourcePath to destPath within the same root.
func (s *Service) Duplicate(ctx MutationCtx, root contract.MgmtFileRootId, sourcePath, destPath string) (*contract.FsEntry, error) {
	ctx.Op = "duplicate"
	sourcePath = normalizeRelPath(sourcePath)
	destPath = normalizeRelPath(destPath)
	if sourcePath == "" || destPath == "" {
		return nil, ErrBadPath
	}
	if err := ValidateRelPath(sourcePath); err != nil {
		return nil, err
	}
	if err := ValidateRelPath(destPath); err != nil {
		return nil, err
	}
	if err := s.checkMutation(ctx, string(root), destPath, 0); err != nil {
		return nil, err
	}

	guard := s.registry.Guard()
	if guard.IsProtected(root, sourcePath) || guard.IsProtected(root, destPath) {
		s.auditError(ctx, string(root), destPath, 0, ErrForbidden)
		return nil, ErrForbidden
	}
	if guard.IsWriteForbidden(root, destPath) {
		s.auditError(ctx, string(root), destPath, 0, ErrForbidden)
		return nil, ErrForbidden
	}

	jail, err := s.registry.OpenJail(root)
	if err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	defer jail.Close()

	if err := jail.ensureParentDir(destPath); err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	if err := jail.CopyEntry(sourcePath, destPath); err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	entry, err := buildFsEntry(jail, guard, root, destPath, filepath.Base(destPath))
	if err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	s.auditSuccess(ctx, string(root), destPath, 0)
	return &entry, nil
}

// Move renames sourcePath to destPath. sourceRoot and destRoot must match.
func (s *Service) Move(ctx MutationCtx, sourceRoot, destRoot contract.MgmtFileRootId, sourcePath, destPath string) (*contract.FsEntry, error) {
	ctx.Op = "move"
	if sourceRoot != destRoot {
		s.auditError(ctx, string(sourceRoot), sourcePath, 0, ErrCrossRoot)
		return nil, ErrCrossRoot
	}
	return s.moveWithinRoot(ctx, sourceRoot, sourcePath, destPath)
}

func (s *Service) moveWithinRoot(ctx MutationCtx, root contract.MgmtFileRootId, sourcePath, destPath string) (*contract.FsEntry, error) {
	sourcePath = normalizeRelPath(sourcePath)
	destPath = normalizeRelPath(destPath)
	if sourcePath == "" || destPath == "" {
		return nil, ErrBadPath
	}
	if err := ValidateRelPath(sourcePath); err != nil {
		return nil, err
	}
	if err := ValidateRelPath(destPath); err != nil {
		return nil, err
	}
	if err := s.checkMutation(ctx, string(root), destPath, 0); err != nil {
		return nil, err
	}

	guard := s.registry.Guard()
	if guard.IsProtected(root, sourcePath) || guard.IsProtected(root, destPath) {
		s.auditError(ctx, string(root), destPath, 0, ErrForbidden)
		return nil, ErrForbidden
	}
	if guard.IsWriteForbidden(root, destPath) {
		s.auditError(ctx, string(root), destPath, 0, ErrForbidden)
		return nil, ErrForbidden
	}

	jail, err := s.registry.OpenJail(root)
	if err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	defer jail.Close()

	if err := jail.ensureParentDir(destPath); err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	if err := jail.RenameEntry(sourcePath, destPath); err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	entry, err := buildFsEntry(jail, guard, root, destPath, filepath.Base(destPath))
	if err != nil {
		s.auditError(ctx, string(root), destPath, 0, err)
		return nil, err
	}
	s.auditSuccess(ctx, string(root), destPath, 0)
	return &entry, nil
}

// Delete removes a file or empty directory at path.
func (s *Service) Delete(ctx MutationCtx, root contract.MgmtFileRootId, path string) error {
	ctx.Op = "delete"
	path = normalizeRelPath(path)
	if path == "" {
		return ErrBadPath
	}
	if err := ValidateRelPath(path); err != nil {
		return err
	}
	if err := s.checkMutation(ctx, string(root), path, 0); err != nil {
		return err
	}

	guard := s.registry.Guard()
	if guard.IsProtected(root, path) {
		s.auditError(ctx, string(root), path, 0, ErrForbidden)
		return ErrForbidden
	}

	jail, err := s.registry.OpenJail(root)
	if err != nil {
		s.auditError(ctx, string(root), path, 0, err)
		return err
	}
	defer jail.Close()

	if err := jail.RemoveEntry(path); err != nil {
		s.auditError(ctx, string(root), path, 0, err)
		return err
	}
	s.auditSuccess(ctx, string(root), path, 0)
	return nil
}

func decodeWriteContent(encoding contract.MgmtFileContentEncoding, content string) ([]byte, error) {
	switch encoding {
	case contract.Utf8:
		if !utf8.ValidString(content) {
			return nil, ErrBadPath
		}
		return []byte(content), nil
	case contract.Base64:
		data, err := base64.StdEncoding.DecodeString(content)
		if err != nil {
			return nil, ErrBadPath
		}
		return data, nil
	default:
		return nil, ErrBadPath
	}
}
