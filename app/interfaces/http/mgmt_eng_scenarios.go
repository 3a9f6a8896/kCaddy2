package httpapi

import (
	"net/http"
	"strconv"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// Engagement scenario store, scenarios. List, Get and Create are implemented
// (S10); the remaining operations stay route skeletons until later stories.

func (e engagementEnv) handleListScenarios(w http.ResponseWriter, r *http.Request) {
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
	page, err := scenariostore.New().List(r.Context(), p, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toScenarioList(page))
}

func (e engagementEnv) handleCreateScenario(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreScenarioCreate
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	detail, err := scenariostore.New().Create(r.Context(), p, scenariostore.CreateInput{
		Name: body.Name, Content: body.Content, CopyOf: body.CopyOf,
	})
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("scenario_create", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", detail.Name))
	writeJSON(w, http.StatusCreated, e.toScenarioDetail(r, svc, detail))
}

// handleValidateScenario lints a candidate document against the engagement's jail
// base and returns the result. It is read-only: it writes nothing, needs no
// X-KCaddy-Mgmt-Action header, and always answers 200 for a readable body (even
// when the document has errors). 400 for malformed/missing content, 404 for an
// unknown engagement.
func (e engagementEnv) handleValidateScenario(w http.ResponseWriter, r *http.Request) {
	var body api.MgmtStoreValidateRequest
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	if body.Content == "" {
		writeStoreError(w, http.StatusBadRequest, "bad_request", "content is required")
		return
	}
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	res := caddyconfig.Lint([]byte(body.Content), caddyconfig.LintOptions{
		JailBase:  p.JailBase,
		DocChecks: caddyconfig.DocChecksError,
	})
	writeJSON(w, http.StatusOK, toValidateResult(res))
}

func (e engagementEnv) handleAdoptScenario(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreAdoptRequest
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	res, err := scenariostore.New().Adopt(r.Context(), p, body.IfMatchSha256)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("scenario_adopt", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", res.Detail.Name))
	writeJSON(w, http.StatusOK, e.toSaveDetail(r, svc, res))
}

func (e engagementEnv) handleGetScenario(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	detail, err := scenariostore.New().Get(r.Context(), p, chi.URLParam(r, "scenarioName"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e.toScenarioDetail(r, svc, detail))
}

func (e engagementEnv) handlePutScenario(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreScenarioWrite
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	name := chi.URLParam(r, "scenarioName")
	res, err := scenariostore.New().Save(r.Context(), p, name, body.Content, body.IfMatchSha256)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("scenario_save", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", name))
	writeJSON(w, http.StatusOK, e.toSaveDetail(r, svc, res))
}

func (e engagementEnv) handleRenameScenario(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreScenarioRename
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	name := chi.URLParam(r, "scenarioName")
	detail, err := scenariostore.New().Rename(r.Context(), p, name, body.Name, body.IfMatchSha256)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("scenario_rename", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", name),
		zap.String("new_name", detail.Name))
	writeJSON(w, http.StatusOK, e.toScenarioDetail(r, svc, detail))
}

func (e engagementEnv) handleDeleteScenario(w http.ResponseWriter, r *http.Request) {
	p, _, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	name := chi.URLParam(r, "scenarioName")
	trashed, err := scenariostore.New().Delete(r.Context(), p, name, r.URL.Query().Get("if_match_sha256"))
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("scenario_delete", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", name),
		zap.String("trashed", trashed))
	writeJSON(w, http.StatusOK, api.MgmtStoreTrashed{Trashed: trashed})
}

func (e engagementEnv) handleActivateScenario(w http.ResponseWriter, r *http.Request) {
	p, svc, ok := e.storeEnv(w, r)
	if !ok {
		return
	}
	var body api.MgmtStoreActivateRequest
	if !decodeStoreJSON(w, r, &body) {
		return
	}
	name := chi.URLParam(r, "scenarioName")
	res, err := scenariostore.New().Activate(r.Context(), p, name, body.IfMatchSha256)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	e.audit("scenario_activate", r,
		zap.String("engagement_id", chi.URLParam(r, "engagementId")),
		zap.String("scenario", name))
	writeJSON(w, http.StatusOK, e.toActivateResult(r, svc, res))
}

// --- API mapping ---

func toScenarioList(page scenariostore.ScenarioPage) api.MgmtStoreScenarioList {
	data := make([]api.MgmtStoreScenario, 0, len(page.Data))
	for _, row := range page.Data {
		data = append(data, toScenarioRow(row))
	}
	return api.MgmtStoreScenarioList{
		Data:       data,
		NextCursor: page.NextCursor,
		Skipped:    int32(page.Skipped),
	}
}

func toScenarioRow(row scenariostore.ScenarioRow) api.MgmtStoreScenario {
	return api.MgmtStoreScenario{
		Name:         row.Name,
		Active:       row.Active,
		InSync:       row.InSync,
		Virtual:      row.Virtual,
		Sha256:       row.SHA256,
		SizeBytes:    row.SizeBytes,
		Mtime:        row.Mtime,
		Valid:        row.Valid,
		ErrorCount:   int32(row.ErrorCount),
		WarningCount: int32(row.WarningCount),
		ObjectCount:  int32(row.ObjectCount),
		Description:  strOrNil(row.Description),
	}
}

// toScenarioDetail maps a store detail, adding pending_reload for the active
// scenario from the scoped service (read outside the store lock).
func (e engagementEnv) toScenarioDetail(r *http.Request, svc *mgmt.Service, d scenariostore.ScenarioDetail) api.MgmtStoreScenarioDetail {
	counts := make(map[string]int32, len(d.ComponentCounts))
	for k, v := range d.ComponentCounts {
		counts[k] = int32(v)
	}
	out := api.MgmtStoreScenarioDetail{
		Name:            d.Name,
		Active:          d.Active,
		InSync:          d.InSync,
		Virtual:         d.Virtual,
		Sha256:          d.SHA256,
		SizeBytes:       d.SizeBytes,
		Mtime:           d.Mtime,
		Valid:           d.Valid,
		ErrorCount:      int32(d.ErrorCount),
		WarningCount:    int32(d.WarningCount),
		ObjectCount:     int32(d.ObjectCount),
		Description:     strOrNil(d.Description),
		Content:         d.Content,
		Issues:          lintIssuesToAPI(d.Issues),
		ComponentCounts: counts,
	}
	if d.Active && svc != nil {
		if doc, err := svc.ReadConfig(r.Context()); err == nil {
			out.PendingReload = doc.PendingReload
		}
	}
	return out
}

// toSaveDetail maps a SaveResult (Save, Adopt), adding removed objects and the
// trash backup path on top of the scenario detail.
func (e engagementEnv) toSaveDetail(r *http.Request, svc *mgmt.Service, res scenariostore.SaveResult) api.MgmtStoreScenarioDetail {
	out := e.toScenarioDetail(r, svc, res.Detail)
	if res.Backup != "" {
		backup := res.Backup
		out.Backup = &backup
	}
	if len(res.Removed) > 0 {
		removed := make([]struct {
			Name string `json:"name"`

			// Section Section id of the config catalog and the engagement scenario store.
			Section api.MgmtConfigSectionId `json:"section"`
		}, 0, len(res.Removed))
		for _, ref := range res.Removed {
			removed = append(removed, struct {
				Name string `json:"name"`

				// Section Section id of the config catalog and the engagement scenario store.
				Section api.MgmtConfigSectionId `json:"section"`
			}{Name: ref.Name, Section: api.MgmtConfigSectionId(ref.Section)})
		}
		out.Removed = &removed
	}
	return out
}

// toActivateResult maps an ActivateResult, adding pending_reload from the scoped
// service read outside the store lock.
func (e engagementEnv) toActivateResult(r *http.Request, svc *mgmt.Service, res scenariostore.ActivateResult) api.MgmtStoreActivateResult {
	out := api.MgmtStoreActivateResult{
		Active: res.Active,
		Sha256: res.SHA256,
		Bytes:  res.Bytes,
		Issues: lintIssuesToAPI(res.Issues),
	}
	if res.Backup != "" {
		backup := res.Backup
		out.Backup = &backup
	}
	if svc != nil {
		if doc, err := svc.ReadConfig(r.Context()); err == nil {
			out.PendingReload = doc.PendingReload
		}
	}
	return out
}

func lintIssuesToAPI(issues []caddyconfig.Issue) []api.MgmtLintIssue {
	out := make([]api.MgmtLintIssue, 0, len(issues))
	for _, iss := range issues {
		m := api.MgmtLintIssue{
			Code:         iss.Code,
			Message:      iss.Message,
			Severity:     api.MgmtLintIssueSeverity(iss.Severity),
			Path:         strOrNil(iss.Path),
			Received:     strOrNil(iss.Received),
			ReceivedKind: strOrNil(iss.ReceivedKind),
			Example:      strOrNil(iss.Example),
		}
		if iss.Line != 0 {
			l := int32(iss.Line)
			m.Line = &l
		}
		if iss.Column != 0 {
			c := int32(iss.Column)
			m.Column = &c
		}
		out = append(out, m)
	}
	return out
}

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// toValidateResult maps a lint result to the validate response: valid is false
// when any issue is an error, issues carry positions where the linter set them,
// and summary lists the section ids present and the object count.
func toValidateResult(res caddyconfig.LintResult) api.MgmtStoreValidateResult {
	sections, objects := validateSummary(res.Root)
	objs := int32(objects)
	out := api.MgmtStoreValidateResult{
		Valid:  !res.HasErrors(),
		Issues: lintIssuesToAPI(res.Issues),
	}
	out.Summary = &struct {
		Objects  *int32    `json:"objects,omitempty"`
		Sections *[]string `json:"sections,omitempty"`
	}{Objects: &objs, Sections: &sections}
	return out
}

// validateSummaryHelperSections maps a helpers.<x> key to its section id.
var validateSummaryHelperSections = map[string]string{
	"headers": "headers", "filters": "filters",
	"matchers": "matchers", "reverse_proxy": "reverse_proxy",
}

// validateSummarySingletons maps a top-level singleton key to its section id.
var validateSummarySingletons = map[string]string{
	"paths": "paths", "coraza": "coraza", "fingerprints": "fingerprints",
	"honeypot": "honeypot", "Caddyfile": "caddyfile",
}

// validateSummary derives the section ids present (in catalogue order) and the
// object count from a lint result node tree. It counts the same objects the
// scenario store projection counts: present singletons, helper map entries and
// sites. Returns an empty (non-nil) section list and zero on an unusable tree.
func validateSummary(root *yaml.Node) ([]string, int) {
	top := root
	if top != nil && top.Kind == yaml.DocumentNode {
		if len(top.Content) == 0 {
			top = nil
		} else {
			top = top.Content[0]
		}
	}
	if top == nil || top.Kind != yaml.MappingNode {
		return []string{}, 0
	}
	counts := map[string]int{}
	for i := 0; i+1 < len(top.Content); i += 2 {
		k := top.Content[i].Value
		v := top.Content[i+1]
		switch {
		case k == "helpers" && v.Kind == yaml.MappingNode:
			for j := 0; j+1 < len(v.Content); j += 2 {
				if sec, ok := validateSummaryHelperSections[v.Content[j].Value]; ok && v.Content[j+1].Kind == yaml.MappingNode {
					counts[sec] += len(v.Content[j+1].Content) / 2
				}
			}
		case k == "sites" && v.Kind == yaml.SequenceNode:
			counts["sites"] += len(v.Content)
		default:
			if sec, ok := validateSummarySingletons[k]; ok {
				counts[sec]++
			}
		}
	}
	sections := make([]string, 0, len(counts))
	total := 0
	for _, id := range caddyconfig.SectionIDs() {
		if c := counts[id]; c > 0 {
			sections = append(sections, id)
			total += c
		}
	}
	return sections, total
}
