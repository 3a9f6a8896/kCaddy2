package httpapi

import (
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"go.uber.org/zap"
)

// ListMgmtFileRoots handles GET /api/v1/mgmt/files/roots.
func (h *APIHandler) ListMgmtFileRoots(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	roots := h.mgmtFiles.ListRoots()
	out := api.MgmtFileRootList{Data: make([]api.MgmtFileRoot, 0, len(roots))}
	for _, root := range roots {
		out.Data = append(out.Data, api.MgmtFileRoot{
			Id:        api.MgmtFileRootId(root.Id),
			Label:     root.Label,
			Available: root.Available,
		})
	}
	writeAPIJSON(w, http.StatusOK, out)
}

// ListMgmtFiles handles GET /api/v1/mgmt/files.
func (h *APIHandler) ListMgmtFiles(w http.ResponseWriter, r *http.Request, params api.ListMgmtFilesParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	path := ""
	if params.Path != nil {
		path = string(*params.Path)
	}
	q := ""
	if params.Q != nil {
		q = string(*params.Q)
	}
	list, err := h.mgmtFiles.List(api.MgmtFileRootId(params.Root), path, q)
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, toAPIMgmtFileList(list))
}

// GetMgmtFileContent handles GET /api/v1/mgmt/files/content.
func (h *APIHandler) GetMgmtFileContent(w http.ResponseWriter, r *http.Request, params api.GetMgmtFileContentParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	content, err := h.mgmtFiles.Read(api.MgmtFileRootId(params.Root), string(params.Path))
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, toAPIMgmtFileContent(content))
}

// PutMgmtFileContent handles PUT /api/v1/mgmt/files/content.
func (h *APIHandler) PutMgmtFileContent(w http.ResponseWriter, r *http.Request, params api.PutMgmtFileContentParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	var body api.MgmtFileWriteBody
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx := mgmtFilesMutationCtx(r, string(params.XKCaddyMgmtAction))
	entry, err := h.mgmtFiles.Write(ctx, api.MgmtFileRootId(body.Root), body.Path, api.MgmtFileContentEncoding(body.Encoding), body.Content)
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, toAPIFsEntry(*entry))
}

// CreateMgmtFileEntry handles POST /api/v1/mgmt/files/entries.
func (h *APIHandler) CreateMgmtFileEntry(w http.ResponseWriter, r *http.Request, params api.CreateMgmtFileEntryParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	var body api.MgmtFileEntryCreateBody
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx := mgmtFilesMutationCtx(r, string(params.XKCaddyMgmtAction))
	entry, err := h.mgmtFiles.Create(ctx, api.MgmtFileRootId(body.Root), body.Path, api.FsEntryKind(body.Kind))
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusCreated, toAPIFsEntry(*entry))
}

// UploadMgmtFile handles POST /api/v1/mgmt/files/upload.
func (h *APIHandler) UploadMgmtFile(w http.ResponseWriter, r *http.Request, params api.UploadMgmtFileParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	if err := r.ParseMultipartForm(mgmtfiles.MaxContentBytes + (1 << 20)); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid multipart form")
		return
	}
	root := api.MgmtFileRootId(strings.TrimSpace(r.FormValue("root")))
	dirPath := r.FormValue("path")
	file, header, err := r.FormFile("file")
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "file field required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, mgmtfiles.MaxContentBytes+1))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "failed to read upload")
		return
	}
	if len(data) > mgmtfiles.MaxContentBytes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "content exceeds 1 MiB limit")
		return
	}
	filename := filepath.Base(header.Filename)
	ctx := mgmtFilesMutationCtx(r, string(params.XKCaddyMgmtAction))
	entry, err := h.mgmtFiles.Upload(ctx, root, dirPath, filename, data)
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusCreated, toAPIFsEntry(*entry))
}

// DuplicateMgmtFile handles POST /api/v1/mgmt/files/duplicate.
func (h *APIHandler) DuplicateMgmtFile(w http.ResponseWriter, r *http.Request, params api.DuplicateMgmtFileParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	var body api.MgmtFileDuplicateBody
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx := mgmtFilesMutationCtx(r, string(params.XKCaddyMgmtAction))
	entry, err := h.mgmtFiles.Duplicate(ctx, api.MgmtFileRootId(body.Root), body.SourcePath, body.DestPath)
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusCreated, toAPIFsEntry(*entry))
}

// MoveMgmtFile handles POST /api/v1/mgmt/files/move.
func (h *APIHandler) MoveMgmtFile(w http.ResponseWriter, r *http.Request, params api.MoveMgmtFileParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	var body api.MgmtFileMoveBody
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	ctx := mgmtFilesMutationCtx(r, string(params.XKCaddyMgmtAction))
	entry, err := h.mgmtFiles.Move(ctx, api.MgmtFileRootId(body.Root), api.MgmtFileRootId(body.Root), body.SourcePath, body.DestPath)
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, toAPIFsEntry(*entry))
}

// DeleteMgmtFile handles DELETE /api/v1/mgmt/files.
func (h *APIHandler) DeleteMgmtFile(w http.ResponseWriter, r *http.Request, params api.DeleteMgmtFileParams) {
	if h == nil || h.mgmtFiles == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable")
		return
	}
	ctx := mgmtFilesMutationCtx(r, string(params.XKCaddyMgmtAction))
	err := h.mgmtFiles.Delete(ctx, api.MgmtFileRootId(params.Root), string(params.Path))
	if err != nil {
		status, code, msg := mgmtFilesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func mgmtFilesMutationCtx(r *http.Request, csrf string) mgmtfiles.MutationCtx {
	ip := r.RemoteAddr
	if host, _, err := net.SplitHostPort(ip); err == nil && host != "" {
		ip = host
	}
	return mgmtfiles.MutationCtx{
		ClientIP:   ip,
		CSRFHeader: csrf,
	}
}

func mgmtFilesErrToHTTP(err error) (int, string, string) {
	switch {
	case errors.Is(err, mgmtfiles.ErrBadPath):
		return http.StatusBadRequest, "bad_request", "invalid path"
	case errors.Is(err, mgmtfiles.ErrForbidden):
		return http.StatusForbidden, "forbidden", "access denied"
	case errors.Is(err, mgmtfiles.ErrNotFound):
		return http.StatusNotFound, "not_found", "entry not found"
	case errors.Is(err, mgmtfiles.ErrPayloadTooLarge):
		return http.StatusRequestEntityTooLarge, "payload_too_large", "content exceeds 1 MiB limit"
	case errors.Is(err, mgmtfiles.ErrConflict):
		return http.StatusConflict, "conflict", "resource conflict"
	case errors.Is(err, mgmtfiles.ErrCSRFRequired):
		return http.StatusForbidden, "forbidden", "CSRF header required"
	case errors.Is(err, mgmtfiles.ErrMutationBindDenied):
		return http.StatusForbidden, "mgmt_fs_public_bind_required",
			"FS mutations require loopback listen or KCADDY_MGMT_ALLOW_FS_MUTATIONS=1"
	case errors.Is(err, mgmtfiles.ErrRateLimited):
		return http.StatusTooManyRequests, "rate_limited", "too many mutation requests"
	case errors.Is(err, mgmtfiles.ErrCrossRoot):
		return http.StatusBadRequest, "bad_request", "cross-root operation not allowed"
	case errors.Is(err, mgmtfiles.ErrRootsUnavailable):
		return http.StatusServiceUnavailable, "roots_unavailable", "filesystem roots unavailable"
	default:
		return http.StatusInternalServerError, "internal_error", "filesystem operation failed"
	}
}

func toAPIMgmtFileList(list *api.MgmtFileList) api.MgmtFileList {
	if list == nil {
		return api.MgmtFileList{Data: []api.FsEntry{}}
	}
	out := api.MgmtFileList{
		Root:      api.MgmtFileRootId(list.Root),
		Path:      list.Path,
		Truncated: list.Truncated,
		Warning:   list.Warning,
		Data:      make([]api.FsEntry, 0, len(list.Data)),
	}
	for _, e := range list.Data {
		out.Data = append(out.Data, toAPIFsEntry(e))
	}
	return out
}

func toAPIMgmtFileContent(c *api.MgmtFileContent) api.MgmtFileContent {
	if c == nil {
		return api.MgmtFileContent{}
	}
	return api.MgmtFileContent{
		Root:     api.MgmtFileRootId(c.Root),
		Path:     c.Path,
		Encoding: api.MgmtFileContentEncoding(c.Encoding),
		Content:  c.Content,
		Size:     c.Size,
		Mime:     c.Mime,
		Writable: c.Writable,
	}
}

func toAPIFsEntry(e api.FsEntry) api.FsEntry {
	return api.FsEntry{
		Path:         e.Path,
		Name:         e.Name,
		Kind:         api.FsEntryKind(e.Kind),
		Size:         e.Size,
		Mtime:        e.Mtime,
		Mime:         e.Mime,
		Downloadable: e.Downloadable,
		Protected:    e.Protected,
	}
}

// newMgmtFilesService builds the mgmt file explorer service from env + redirector YAML.
func newMgmtFilesService(cfg *config.Config, logger *zap.Logger) *mgmtfiles.Service {
	cfgPath := strings.TrimSpace(os.Getenv(globallogger.EnvRedirectorConfig))
	if cfgPath == "" {
		cfgPath = "config/kcaddy.yaml"
	}
	doc, err := globallogger.LoadRedirectorDocument(cfgPath)
	var reg *mgmtfiles.RootRegistry
	if err == nil {
		reg, err = mgmtfiles.NewRootRegistry(cfgPath, doc)
	}
	if err != nil || reg == nil {
		reg, _ = mgmtfiles.NewRootRegistry("", nil)
	}
	opts := []mgmtfiles.ServiceOption{}
	if logger != nil {
		opts = append(opts, mgmtfiles.WithLogger(logger.Named("mgmtfiles")))
	}
	if cfg != nil {
		opts = append(opts, mgmtfiles.WithListenHost(cfg.Server.Host))
	}
	return mgmtfiles.NewService(reg, opts...)
}
