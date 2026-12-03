package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/go-chi/chi/v5"
)

// renderRequest is the strict JSON shape of POST /mgmt/config/starters/{id}/render.
type renderRequest struct {
	Vars map[string]any `json:"vars"`
}

// renderOK is the 200 response shape.
type renderOK struct {
	YAML     string   `json:"yaml"`
	Warnings []string `json:"warnings"`
}

// fieldErrorWire is the 400 per-field shape.
type fieldErrorWire struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// renderErrors is the 400 response shape.
type renderErrors struct {
	Errors []fieldErrorWire `json:"errors"`
}

// handleGetConfigStarterVariables serves the variables schema JSON for a
// built-in starter. 404 if unknown; otherwise the embedded raw bytes.
func (e mgmtRouteEnv) handleGetConfigStarterVariables(w http.ResponseWriter, req *http.Request) {
	id := chi.URLParam(req, "id")
	raw, err := scenariostore.Variables(id)
	if err != nil {
		writeMgmtError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// handlePostConfigStarterRender renders a starter from supplied vars. On
// RenderError with Fields → 400 with the field list; on other errors → 422.
func (e mgmtRouteEnv) handlePostConfigStarterRender(w http.ResponseWriter, req *http.Request) {
	id := chi.URLParam(req, "id")
	if _, err := scenariostore.Variables(id); err != nil {
		writeMgmtError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	var body renderRequest
	dec := json.NewDecoder(req.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeMgmtError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	res, err := scenariostore.Render(id, body.Vars)
	if err != nil {
		var re *scenariostore.RenderError
		if errors.As(err, &re) && len(re.Fields) > 0 {
			out := renderErrors{Errors: make([]fieldErrorWire, 0, len(re.Fields))}
			for _, fe := range re.Fields {
				out.Errors = append(out.Errors, fieldErrorWire(fe))
			}
			writeJSON(w, http.StatusBadRequest, out)
			return
		}
		writeMgmtError(w, http.StatusUnprocessableEntity, "render_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, renderOK{YAML: string(res.YAML), Warnings: res.Warnings})
}
