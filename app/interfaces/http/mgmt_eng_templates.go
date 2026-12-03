package httpapi

import (
	"net/http"
	"strconv"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Engagement scenario store, templates (plus disable, which turns a component into
// a template). A template is one object fragment stored as its own file, shared
// by every scenario of the engagement. Enable moves a template into a scenario;
// disable moves a scenario component out into a template.

func (e engagementEnv) handleDisableComponent(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreDisableRequest
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	id, _ := uuid.Parse(chi.URLParam(r, "componentId"))
	res, err := scenariostore.New().DisableComponent(r.Context(), p,
		chi.URLParam(r, "scenarioName"), chi.URLParam(r, "section"), id,
		body.IfMatchSha256, body.TemplateName)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("component_disable", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", chi.URLParam(r, "scenarioName")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("template", res.Template.Name))
	writeJSON(w, http.StatusOK, api.MgmtStoreDisableResult{
		ScenarioSha256: res.ScenarioSHA256,
		Template:       toTemplateRow(res.Template),
	})
}

func (e engagementEnv) handleListTemplates(w http.ResponseWriter, r *http.Request) {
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
	page, err := scenariostore.New().ListTemplates(r.Context(), p,
		r.URL.Query().Get("section"), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTemplateList(page))
}

func (e engagementEnv) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreTemplateCreate
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	in := scenariostore.TemplateInput{
		Name: body.Name, Note: body.Note, Values: body.Values, CopyOf: body.CopyOf,
	}
	detail, err := scenariostore.New().CreateTemplate(r.Context(), p, chi.URLParam(r, "section"), in)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("template_create", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("name", detail.Name))
	writeJSON(w, http.StatusCreated, toTemplateDetail(detail))
}

// handleValidateTemplate lints a candidate fragment and returns the issues. It is
// read-only and always answers 200 for a readable body.
func (e engagementEnv) handleValidateTemplate(w http.ResponseWriter, r *http.Request) {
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
	issues, err := scenariostore.New().ValidateTemplate(r.Context(), p,
		chi.URLParam(r, "section"), name, body.Values)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTemplateValidateResult(issues))
}

func (e engagementEnv) handleGetTemplate(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	if !checkTemplateName(w, chi.URLParam(r, "templateName")) {
		return
	}
	detail, err := scenariostore.New().GetTemplate(r.Context(), p,
		chi.URLParam(r, "section"), chi.URLParam(r, "templateName"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toTemplateDetail(detail))
}

func (e engagementEnv) handlePutTemplate(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreTemplateWrite
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	if !checkTemplateName(w, chi.URLParam(r, "templateName")) {
		return
	}
	in := scenariostore.TemplateInput{Note: body.Note, Values: body.Values, IfMatchSHA256: body.IfMatchSha256}
	if body.Name != nil {
		in.Name = *body.Name
	}
	detail, err := scenariostore.New().UpdateTemplate(r.Context(), p,
		chi.URLParam(r, "section"), chi.URLParam(r, "templateName"), in)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("template_update", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("name", detail.Name))
	writeJSON(w, http.StatusOK, toTemplateDetail(detail))
}

func (e engagementEnv) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	if !checkTemplateName(w, chi.URLParam(r, "templateName")) {
		return
	}
	trashed, err := scenariostore.New().DeleteTemplate(r.Context(), p,
		chi.URLParam(r, "section"), chi.URLParam(r, "templateName"), r.URL.Query().Get("if_match_sha256"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("template_delete", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("trashed", trashed))
	writeJSON(w, http.StatusOK, api.MgmtStoreTrashed{Trashed: trashed})
}

func (e engagementEnv) handleEnableTemplate(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreEnableRequest
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	if !checkTemplateName(w, chi.URLParam(r, "templateName")) {
		return
	}
	res, err := scenariostore.New().EnableTemplate(r.Context(), p,
		chi.URLParam(r, "section"), chi.URLParam(r, "templateName"), body.Scenario, body.IfMatchSha256, body.Name)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("template_enable", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("section", chi.URLParam(r, "section")),
		zap.String("scenario", body.Scenario),
		zap.String("name", res.Component.Name))
	writeJSON(w, http.StatusOK, api.MgmtStoreEnableResult{
		Component:      toComponentDetail(res.Component),
		ScenarioSha256: res.ScenarioSHA256,
		Trashed:        res.Trashed,
	})
}

// --- API mapping ---

func toTemplateList(page scenariostore.TemplatePage) api.MgmtStoreTemplateList {
	data := make([]api.MgmtStoreTemplate, 0, len(page.Data))
	for _, row := range page.Data {
		data = append(data, toTemplateRow(row))
	}
	return api.MgmtStoreTemplateList{Data: data, NextCursor: page.NextCursor}
}

func toTemplateRow(row scenariostore.TemplateRow) api.MgmtStoreTemplate {
	return api.MgmtStoreTemplate{
		IssueCount: int32(row.IssueCount),
		Mtime:      row.Mtime,
		Name:       row.Name,
		Note:       strOrNil(row.Note),
		Section:    api.MgmtConfigSectionId(row.Section),
		Sha256:     row.SHA256,
		Valid:      row.Valid,
	}
}

func toTemplateDetail(d scenariostore.TemplateDetail) api.MgmtStoreTemplateDetail {
	return api.MgmtStoreTemplateDetail{
		IssueCount: int32(d.IssueCount),
		Issues:     lintIssuesToAPI(d.Issues),
		Mtime:      d.Mtime,
		Name:       d.Name,
		Note:       strOrNil(d.Note),
		Section:    api.MgmtConfigSectionId(d.Section),
		Sha256:     d.SHA256,
		Valid:      d.Valid,
		Values:     d.Values,
		Yaml:       d.YAML,
	}
}

func toTemplateValidateResult(issues []caddyconfig.Issue) api.MgmtStoreValidateResult {
	valid := true
	for _, iss := range issues {
		if iss.Severity == caddyconfig.SeverityError {
			valid = false
		}
	}
	return api.MgmtStoreValidateResult{Valid: valid, Issues: lintIssuesToAPI(issues)}
}
