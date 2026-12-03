package httpapi

import (
	"net/http"
	"strconv"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Engagement scenario store, components (S18). Components are the named objects
// inside a scenario, edited one at a time; the store applies each edit to the
// whole-file scenario without destroying the rest. handleDisableComponent lives
// in the templates file (S22).

func (e engagementEnv) handleListComponents(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	page, err := scenariostore.New().ListComponents(r.Context(), p,
		chi.URLParam(r, "scenarioName"), r.URL.Query().Get("section"),
		r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toComponentList(page))
}

func (e engagementEnv) handleGetComponent(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	id, _ := uuid.Parse(chi.URLParam(r, "componentId"))
	detail, err := scenariostore.New().GetComponent(r.Context(), p,
		chi.URLParam(r, "scenarioName"), chi.URLParam(r, "section"), id)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toComponentDetail(detail))
}

func (e engagementEnv) handleCreateComponent(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreComponentCreate
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	in := scenariostore.ComponentInput{
		Name: body.Name, Note: body.Note, Values: body.Values,
		CopyOf: body.CopyOf, IfMatchSHA256: body.IfMatchSha256,
	}
	res, err := scenariostore.New().CreateComponent(r.Context(), p,
		chi.URLParam(r, "scenarioName"), chi.URLParam(r, "section"), in)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("component_create", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", chi.URLParam(r, "scenarioName")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("name", res.Component.Name))
	writeJSON(w, http.StatusCreated, e.toComponentResult(r, svc, res))
}

func (e engagementEnv) handlePutComponent(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreComponentWrite
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	id, _ := uuid.Parse(chi.URLParam(r, "componentId"))
	in := scenariostore.ComponentInput{
		Note: body.Note, Values: body.Values, IfMatchSHA256: body.IfMatchSha256,
	}
	if body.Name != nil {
		in.Name = *body.Name
	}
	res, err := scenariostore.New().UpdateComponent(r.Context(), p,
		chi.URLParam(r, "scenarioName"), chi.URLParam(r, "section"), id, in)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("component_update", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", chi.URLParam(r, "scenarioName")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("name", res.Component.Name))
	writeJSON(w, http.StatusOK, e.toComponentResult(r, svc, res))
}

func (e engagementEnv) handleDeleteComponent(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	id, _ := uuid.Parse(chi.URLParam(r, "componentId"))
	trashed, sha, err := scenariostore.New().DeleteComponent(r.Context(), p,
		chi.URLParam(r, "scenarioName"), chi.URLParam(r, "section"), id,
		r.URL.Query().Get("if_match_sha256"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("component_delete", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", chi.URLParam(r, "scenarioName")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("trashed", trashed))
	scenarioSha := sha
	writeJSON(w, http.StatusOK, api.MgmtStoreTrashed{Trashed: trashed, ScenarioSha256: &scenarioSha})
}

// handleValidateComponent applies a candidate value to an in-memory copy of the
// scenario and returns the issues. It is read-only and always answers 200 for a
// readable body.
func (e engagementEnv) handleValidateComponent(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreComponentValidateRequest
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	name := ""
	if body.Name != nil {
		name = *body.Name
	}
	issues, objectPath, err := scenariostore.New().ValidateComponent(r.Context(), p,
		chi.URLParam(r, "scenarioName"), chi.URLParam(r, "section"), name, body.Values)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toComponentValidateResult(issues, objectPath))
}

// --- API mapping ---

func toComponentList(page scenariostore.ComponentPage) api.MgmtStoreComponentList {
	data := make([]api.MgmtStoreComponent, 0, len(page.Data))
	for _, row := range page.Data {
		data = append(data, toComponentRow(row))
	}
	return api.MgmtStoreComponentList{Data: data, NextCursor: page.NextCursor}
}

func toComponentRow(row scenariostore.ComponentRow) api.MgmtStoreComponent {
	id := row.ID
	return api.MgmtStoreComponent{
		Id:                id,
		Section:           api.MgmtConfigSectionId(row.Section),
		Name:              row.Name,
		Note:              strOrNil(row.Note),
		Values:            row.Values,
		IssueCount:        int32(row.IssueCount),
		ReferencedByCount: int32(row.ReferencedByCount),
	}
}

func toComponentDetail(d scenariostore.ComponentDetail) api.MgmtStoreComponentDetail {
	id := d.ID
	return api.MgmtStoreComponentDetail{
		Id:      id,
		Section: api.MgmtConfigSectionId(d.Section),
		Name:    d.Name,
		Note:    strOrNil(d.Note),
		Values:  d.Values,
		Yaml:    d.YAML,
		// The store already filters detail issues to those under the object path,
		// so none is outside_object.
		Issues:            lintIssuesToAPI(d.Issues),
		IssueCount:        int32(d.IssueCount),
		ReferencedBy:      referencesToAPI(d.ReferencedBy),
		ReferencedByCount: int32(d.ReferencedByCount),
	}
}

// toComponentResult maps a write result, adding pending_reload from the scoped
// service when the edited scenario is active.
func (e engagementEnv) toComponentResult(r *http.Request, svc *mgmt.Service, res scenariostore.ComponentResult) api.MgmtStoreComponentResult {
	out := api.MgmtStoreComponentResult{
		Component:      toComponentDetail(res.Component),
		ScenarioSha256: res.ScenarioSHA256,
		Warnings:       lintIssuesToAPI(res.Warnings),
	}
	if res.RenamedRefs > 0 || len(res.UnrewrittenRefs) > 0 {
		renamed := int32(res.RenamedRefs)
		out.RenamedRefs = &renamed
	}
	if len(res.UnrewrittenRefs) > 0 {
		refs := referencesToAPI(res.UnrewrittenRefs)
		out.UnrewrittenRefs = &refs
	}
	if res.ScenarioActive && svc != nil {
		if doc, err := svc.ReadConfig(r.Context()); err == nil {
			out.PendingReload = doc.PendingReload
		}
	}
	return out
}

func toComponentValidateResult(issues []caddyconfig.Issue, objectPath string) api.MgmtStoreValidateResult {
	valid := true
	for _, iss := range issues {
		if iss.Severity == caddyconfig.SeverityError {
			valid = false
		}
	}
	return api.MgmtStoreValidateResult{
		Valid:  valid,
		Issues: objectIssuesToAPI(issues, objectPath),
	}
}
