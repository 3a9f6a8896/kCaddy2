package httpapi

import (
	"errors"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtscenario"
)

func newScenarioService(mgmtSvc *mgmt.Service) *mgmtscenario.Service {
	var cfg mgmtscenario.ConfigReader
	if mgmtSvc != nil {
		cfg = mgmtSvc
	}
	return mgmtscenario.New(cfg)
}

// ListMgmtScenarios handles GET /api/v1/mgmt/scenarios.
func (h *APIHandler) ListMgmtScenarios(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.scenarios == nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load scenarios")
		return
	}
	list, err := h.scenarios.List(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load scenarios")
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}

// GetMgmtScenario handles GET /api/v1/mgmt/scenarios/{scenarioId}.
func (h *APIHandler) GetMgmtScenario(w http.ResponseWriter, r *http.Request, scenarioId api.MgmtScenarioId) {
	if h == nil || h.scenarios == nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load scenario")
		return
	}
	detail, err := h.scenarios.Get(r.Context(), scenarioId)
	if errors.Is(err, mgmtscenario.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load scenario")
		return
	}
	writeAPIJSON(w, http.StatusOK, detail)
}

// ListMgmtScenarioComponents handles GET /api/v1/mgmt/scenarios/{scenarioId}/components/{section}.
func (h *APIHandler) ListMgmtScenarioComponents(w http.ResponseWriter, r *http.Request, scenarioId api.MgmtScenarioId, section api.MgmtComponentSectionPath) {
	if h == nil || h.scenarios == nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load components")
		return
	}
	if !section.Valid() {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid section")
		return
	}
	list, err := h.scenarios.ListComponents(r.Context(), scenarioId, section)
	if errors.Is(err, mgmtscenario.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	if errors.Is(err, mgmtscenario.ErrInvalidSection) {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid section")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load components")
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}

// GetMgmtScenarioComponent handles GET /api/v1/mgmt/scenarios/{scenarioId}/components/{section}/{componentId}.
func (h *APIHandler) GetMgmtScenarioComponent(w http.ResponseWriter, r *http.Request, scenarioId api.MgmtScenarioId, section api.MgmtComponentSectionPath, componentId api.MgmtComponentId) {
	if h == nil || h.scenarios == nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load component")
		return
	}
	if !section.Valid() {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid section")
		return
	}
	comp, err := h.scenarios.GetComponent(r.Context(), scenarioId, section, componentId)
	if errors.Is(err, mgmtscenario.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "component not found")
		return
	}
	if errors.Is(err, mgmtscenario.ErrInvalidSection) {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid section")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load component")
		return
	}
	writeAPIJSON(w, http.StatusOK, comp)
}

// PostMgmtScenarioComponentValidate handles POST /api/v1/mgmt/scenarios/{scenarioId}/components/{section}/validate.
func (h *APIHandler) PostMgmtScenarioComponentValidate(w http.ResponseWriter, r *http.Request, scenarioId api.MgmtScenarioId, section api.MgmtComponentSectionPath) {
	if h == nil || h.scenarios == nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to validate component")
		return
	}
	if !section.Valid() {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid section")
		return
	}
	var body api.MgmtComponentValidateRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	if body.Payload == nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	got, err := h.scenarios.ValidateSection(r.Context(), scenarioId, section, body.Payload)
	if errors.Is(err, mgmtscenario.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "scenario not found")
		return
	}
	if errors.Is(err, mgmtscenario.ErrInvalidSection) {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "invalid section")
		return
	}
	if errors.Is(err, mgmtscenario.ErrOversize) {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to validate component")
		return
	}
	issues := got.Issues
	if issues == nil {
		issues = []api.MgmtIssue{}
	}
	if got.HasError() {
		var errBody api.MgmtComponentValidateError
		errBody.Error.Code = "validation_failed"
		errBody.Error.Message = "component validation failed"
		errBody.Issues = issues
		writeAPIJSON(w, http.StatusUnprocessableEntity, errBody)
		return
	}
	writeAPIJSON(w, http.StatusOK, api.MgmtComponentValidateResult{Ok: true, Issues: issues})
}
