package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtsignatures"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/google/uuid"
)

func newSignaturesService(db *store.DB, logs *globallogger.Service) *mgmtsignatures.Service {
	deps := mgmtsignatures.Deps{DB: db, Reloader: caddydclient.New()}
	if logs != nil {
		deps.Source = logs
	}
	return mgmtsignatures.New(deps)
}

func (h *APIHandler) signaturesPIIBindOK() bool {
	return h != nil && h.cfg != nil && h.cfg.MgmtLogsBindAllowsLiveBodies()
}

func (h *APIHandler) signaturesControlBindOK() bool {
	return h != nil && h.cfg != nil && h.cfg.MgmtControlBindAllows()
}

func writeSignaturesPIIForbidden(w http.ResponseWriter) {
	writeAPIError(w, http.StatusForbidden, "mgmt_signatures_pii_bind_required",
		"live /mgmt/signatures requires loopback server.host or server.allow_public_mgmt_logs: true")
}

func writeSignaturesControlForbidden(w http.ResponseWriter) {
	writeAPIError(w, http.StatusForbidden, "mgmt_signatures_control_bind_required",
		"mutating /mgmt/signatures requires loopback server.host or server.allow_public_mgmt_control: true")
}

func signaturesErrToHTTP(err error) (int, string, string) {
	switch {
	case errors.Is(err, mgmtsignatures.ErrInvalidCursor):
		return http.StatusBadRequest, "bad_request", "invalid cursor"
	case errors.Is(err, mgmtsignatures.ErrBadRequest):
		return http.StatusBadRequest, "bad_request", "invalid signature"
	case errors.Is(err, mgmtsignatures.ErrConflict):
		return http.StatusConflict, "conflict", "signature already exists"
	case errors.Is(err, mgmtsignatures.ErrNotFound):
		return http.StatusNotFound, "not_found", "signature not found"
	case errors.Is(err, mgmtsignatures.ErrIngestInProgress):
		return http.StatusServiceUnavailable, "ingest_in_progress", "signature ingest already running"
	case errors.Is(err, mgmtsignatures.ErrDuckDBRequired):
		return http.StatusNotImplemented, "duckdb_required",
			"signature ingest requires a binary built with -tags duckdb and CGO_ENABLED=1"
	case errors.Is(err, mgmtsignatures.ErrDatabaseRequired):
		return http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres"
	case errors.Is(err, mgmtsignatures.ErrPathEscape):
		return http.StatusBadRequest, "bad_request", "path is outside allow-roots"
	case errors.Is(err, mgmtsignatures.ErrPayloadTooLarge):
		return http.StatusRequestEntityTooLarge, "payload_too_large", "import payload too large"
	case errors.Is(err, mgmtsignatures.ErrReloadRefused):
		return http.StatusConflict, "reload_refused", "caddy reload refused"
	case errors.Is(err, mgmtsignatures.ErrDaemonUnreachable):
		return http.StatusBadGateway, "daemon_unreachable", "kcaddyd not reachable on caddyd.sock"
	case errors.Is(err, mgmtsignatures.ErrMaterializeInProgress):
		return http.StatusServiceUnavailable, "materialize_in_progress", "signature materialize already running"
	case errors.Is(err, mgmtsignatures.ErrAssetsWrite):
		return http.StatusServiceUnavailable, "assets_write_failed", "could not write signature list files"
	default:
		return http.StatusInternalServerError, "internal_error", "unexpected error"
	}
}

func emptySignatureList(limit int32) api.MgmtSignatureList {
	if limit <= 0 {
		limit = 100
	}
	return api.MgmtSignatureList{Data: []api.MgmtSignature{}, Limit: limit, NextCursor: nil}
}

// ListMgmtSignatures handles GET /api/v1/mgmt/signatures.
func (h *APIHandler) ListMgmtSignatures(w http.ResponseWriter, r *http.Request, params api.ListMgmtSignaturesParams) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		lim := int32(100)
		if params.Limit != nil {
			lim = *params.Limit
		}
		writeAPIJSON(w, http.StatusOK, emptySignatureList(lim))
		return
	}
	list, err := h.signatures.List(r.Context(), params)
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}

// CreateMgmtSignature handles POST /api/v1/mgmt/signatures.
func (h *APIHandler) CreateMgmtSignature(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres")
		return
	}
	var body api.MgmtSignatureCreate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	detail, err := h.signatures.Create(r.Context(), body)
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusCreated, detail)
}

// GetMgmtSignature handles GET /api/v1/mgmt/signatures/{signatureId}.
func (h *APIHandler) GetMgmtSignature(w http.ResponseWriter, r *http.Request, signatureId api.SignatureId) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusNotFound, "not_found", "signature not found")
		return
	}
	detail, err := h.signatures.Get(r.Context(), uuid.UUID(signatureId))
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, detail)
}

// PatchMgmtSignature handles PATCH /api/v1/mgmt/signatures/{signatureId}.
func (h *APIHandler) PatchMgmtSignature(w http.ResponseWriter, r *http.Request, signatureId api.SignatureId) {
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres")
		return
	}
	var body api.MgmtSignaturePatch
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	detail, err := h.signatures.Patch(r.Context(), uuid.UUID(signatureId), body)
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, detail)
}

// DeleteMgmtSignature handles DELETE /api/v1/mgmt/signatures/{signatureId}.
func (h *APIHandler) DeleteMgmtSignature(w http.ResponseWriter, r *http.Request, signatureId api.SignatureId) {
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres")
		return
	}
	if err := h.signatures.Delete(r.Context(), uuid.UUID(signatureId)); err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// IngestMgmtSignatures handles POST /api/v1/mgmt/signatures/ingest.
// No JSON body is decoded (ingest has no large payload).
func (h *APIHandler) IngestMgmtSignatures(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusNotImplemented, "duckdb_required",
			"signature ingest requires a binary built with -tags duckdb and CGO_ENABLED=1")
		return
	}
	result, err := h.signatures.Ingest(r.Context())
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

// ListMgmtSignatureSources handles GET /api/v1/mgmt/signatures/sources.
func (h *APIHandler) ListMgmtSignatureSources(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	empty := api.MgmtSignatureSourceList{Data: []api.MgmtSignatureSource{}}
	if h == nil || h.signatures == nil {
		writeAPIJSON(w, http.StatusOK, empty)
		return
	}
	list, err := h.signatures.ListSources(r.Context())
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}

// ApplyMgmtSignatureModules handles POST /api/v1/mgmt/signatures/sources/apply.
func (h *APIHandler) ApplyMgmtSignatureModules(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres")
		return
	}
	var body api.MgmtSignatureApplyRequest
	if r.Body != nil {
		err := decodeJSON(r, &body)
		if err != nil && !errors.Is(err, io.EOF) {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
	}
	result, err := h.signatures.Apply(r.Context(), body)
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

// RefreshMgmtSignatureSource handles POST /api/v1/mgmt/signatures/sources/{sourceId}/refresh.
func (h *APIHandler) RefreshMgmtSignatureSource(w http.ResponseWriter, r *http.Request, sourceId api.SourceId) {
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres")
		return
	}
	src, err := h.signatures.Refresh(r.Context(), uuid.UUID(sourceId))
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, src)
}

func emptySignatureExportPage(limit int32) api.MgmtSignatureExportPage {
	if limit <= 0 {
		limit = 100
	}
	return api.MgmtSignatureExportPage{
		Data:          []api.MgmtSignatureExport{},
		Limit:         limit,
		NextCursor:    nil,
		SchemaVersion: api.MgmtSignatureExportPageSchemaVersionN1,
	}
}

func isMaxBytesError(err error) bool {
	if err == nil {
		return false
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "http: request body too large")
}

// ExportMgmtSignatures handles GET /api/v1/mgmt/signatures/export.
func (h *APIHandler) ExportMgmtSignatures(w http.ResponseWriter, r *http.Request, params api.ExportMgmtSignaturesParams) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		lim := int32(100)
		if params.Limit != nil {
			lim = *params.Limit
		}
		writeAPIJSON(w, http.StatusOK, emptySignatureExportPage(lim))
		return
	}
	page, err := h.signatures.ExportPage(r.Context(), params)
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, page)
}

// ExportMgmtSignature handles GET /api/v1/mgmt/signatures/{signatureId}/export.
func (h *APIHandler) ExportMgmtSignature(w http.ResponseWriter, r *http.Request, signatureId api.SignatureId) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusNotFound, "not_found", "signature not found")
		return
	}
	doc, err := h.signatures.ExportOne(r.Context(), uuid.UUID(signatureId))
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, doc)
}

// ImportMgmtSignatures handles POST /api/v1/mgmt/signatures/import.
func (h *APIHandler) ImportMgmtSignatures(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if r.Body == nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	var body api.MgmtSignatureImportRequest
	if err := decodeJSON(r, &body); err != nil {
		if isMaxBytesError(err) {
			writeAPIError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "import payload too large")
			return
		}
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	if len(body.Items) > 100 {
		writeAPIError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "import payload too large")
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres")
		return
	}
	result, err := h.signatures.Import(r.Context(), body)
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func signaturesServiceOrEmpty(h *APIHandler) *mgmtsignatures.Service {
	if h != nil && h.signatures != nil {
		return h.signatures
	}
	return mgmtsignatures.New(mgmtsignatures.Deps{})
}

// GetMgmtSignatureHoneypot handles GET /api/v1/mgmt/signatures/honeypot.
func (h *APIHandler) GetMgmtSignatureHoneypot(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	hp, err := signaturesServiceOrEmpty(h).HoneypotStatus()
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, hp)
}

// MaterializeMgmtSignatures handles POST /api/v1/mgmt/signatures/materialize.
func (h *APIHandler) MaterializeMgmtSignatures(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesControlBindOK() {
		writeSignaturesControlForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database_required", "signatures catalog requires postgres")
		return
	}
	st, err := h.signatures.Materialize(r.Context())
	if err != nil {
		if errors.Is(err, mgmtsignatures.ErrReloadRefused) {
			writeAPIJSON(w, http.StatusConflict, st)
			return
		}
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, st)
}

// GetMgmtSignatureMaterializeStatus handles GET /api/v1/mgmt/signatures/materialize/status.
func (h *APIHandler) GetMgmtSignatureMaterializeStatus(w http.ResponseWriter, r *http.Request) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	writeAPIJSON(w, http.StatusOK, signaturesServiceOrEmpty(h).MaterializeStatus())
}

// ListMgmtSignatureEvents handles GET /api/v1/mgmt/signatures/{signatureId}/events.
func (h *APIHandler) ListMgmtSignatureEvents(w http.ResponseWriter, r *http.Request, signatureId api.SignatureId, params api.ListMgmtSignatureEventsParams) {
	if !h.signaturesPIIBindOK() {
		writeSignaturesPIIForbidden(w)
		return
	}
	if h == nil || h.signatures == nil {
		writeAPIError(w, http.StatusNotFound, "not_found", "signature not found")
		return
	}
	list, err := h.signatures.ListEvents(r.Context(), uuid.UUID(signatureId), params)
	if err != nil {
		status, code, msg := signaturesErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}
