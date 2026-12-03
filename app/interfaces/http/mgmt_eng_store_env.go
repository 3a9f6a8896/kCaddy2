package httpapi

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/engagement"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/go-chi/chi/v5"
)

// storeEnv resolves the engagement a scenario store request targets: its store
// directory and jail base, and the engagement-scoped mgmt Service. It writes a
// 404 (or 500) and returns ok=false when the engagement cannot be resolved.
func (e engagementEnv) storeEnv(w http.ResponseWriter, r *http.Request) (scenariostore.Paths, *mgmt.Service, bool) {
	m := e.mgr(w)
	if m == nil {
		return scenariostore.Paths{}, nil, false
	}
	id := chi.URLParam(r, "engagementId")
	client, eng, err := m.Client(id)
	if err != nil {
		writeStoreErr(w, err)
		return scenariostore.Paths{}, nil, false
	}
	dir, err := m.Dir(id)
	if err != nil {
		writeStoreErr(w, err)
		return scenariostore.Paths{}, nil, false
	}
	jail := strings.TrimSpace(os.Getenv("KCADDY_ROOT"))
	if jail == "" {
		jail = filepath.Dir(eng.ConfigPath)
	}
	svc := e.svc.ForEngagement(eng.ConfigPath, client)
	return scenariostore.Paths{Dir: dir, ConfigPath: eng.ConfigPath, JailBase: jail}, svc, true
}

// writeStoreErr maps a store or engagement error to its stable MgmtStoreError code.
func writeStoreErr(w http.ResponseWriter, err error) {
	var ve *scenariostore.ValidationError
	var ace *scenariostore.ActiveCopyError
	var refErr *scenariostore.ReferencedError
	switch {
	case errors.As(err, &ve):
		var issues []api.MgmtLintIssue
		if ve.ObjectPath != "" {
			issues = objectIssuesToAPI(ve.Issues, ve.ObjectPath)
		} else {
			issues = lintIssuesToAPI(ve.Issues)
		}
		writeStoreError(w, http.StatusUnprocessableEntity, "validation_failed", "scenario document has errors",
			func(b *api.MgmtStoreError) { b.Issues = &issues })
	case errors.As(err, &refErr):
		refs := referencesToAPI(refErr.References)
		writeStoreError(w, http.StatusConflict, "component_referenced", "component is still referenced",
			func(b *api.MgmtStoreError) { b.References = &refs })
	case errors.Is(err, scenariostore.ErrInvalidSection):
		writeStoreError(w, http.StatusBadRequest, "invalid_section", err.Error())
	case errors.Is(err, scenariostore.ErrComponentExists):
		writeStoreError(w, http.StatusConflict, "component_exists", err.Error())
	case errors.Is(err, scenariostore.ErrTemplateExists):
		writeStoreError(w, http.StatusConflict, "template_exists", err.Error())
	case errors.Is(err, scenariostore.ErrAmbiguous):
		writeStoreError(w, http.StatusConflict, "conflict", err.Error())
	case errors.As(err, &ace):
		saved := ace.ScenarioSaved
		writeStoreError(w, http.StatusInternalServerError, "active_copy_failed",
			"scenario saved but kcaddy.yaml copy failed",
			func(b *api.MgmtStoreError) { b.ScenarioSaved = &saved })
	case errors.Is(err, scenariostore.ErrConflict):
		writeStoreError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, scenariostore.ErrActiveDrift):
		writeStoreError(w, http.StatusConflict, "active_drift", err.Error())
	case errors.Is(err, scenariostore.ErrScenarioActive):
		writeStoreError(w, http.StatusConflict, "scenario_active", err.Error())
	case errors.Is(err, scenariostore.ErrNotFound), errors.Is(err, engagement.ErrNotFound):
		writeStoreError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, scenariostore.ErrInvalidName):
		writeStoreError(w, http.StatusBadRequest, "invalid_name", err.Error())
	case errors.Is(err, scenariostore.ErrBadRequest):
		writeStoreError(w, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, scenariostore.ErrNameExists):
		writeStoreError(w, http.StatusConflict, "name_exists", err.Error())
	case errors.Is(err, scenariostore.ErrLimitReached):
		writeStoreError(w, http.StatusConflict, "limit_reached", err.Error())
	default:
		writeStoreError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

// checkTemplateName rejects a {templateName} path parameter that fails the
// template name grammar with 400 invalid_name, before any store call builds a
// path. It returns false when it has written the error.
func checkTemplateName(w http.ResponseWriter, name string) bool {
	if !scenariostore.ValidTemplateName(name) {
		writeStoreError(w, http.StatusBadRequest, "invalid_name", "template name is not valid")
		return false
	}
	return true
}

// objectIssuesToAPI maps issues for a component response, flagging every issue
// whose path is not under objectPath with outside_object.
func objectIssuesToAPI(issues []caddyconfig.Issue, objectPath string) []api.MgmtLintIssue {
	out := lintIssuesToAPI(issues)
	for i := range out {
		path := ""
		if out[i].Path != nil {
			path = *out[i].Path
		}
		if !pathUnderObject(path, objectPath) {
			outside := true
			out[i].OutsideObject = &outside
		}
	}
	return out
}

// pathUnderObject reports whether an issue path lies at or under objectPath.
func pathUnderObject(p, objectPath string) bool {
	if objectPath == "" {
		return true
	}
	return p == objectPath || strings.HasPrefix(p, objectPath+".") || strings.HasPrefix(p, objectPath+"[")
}

// referencesToAPI maps resolved store references to the API shape.
func referencesToAPI(refs []scenariostore.Reference) []api.MgmtStoreReference {
	out := make([]api.MgmtStoreReference, 0, len(refs))
	for _, r := range refs {
		id := r.ID
		out = append(out, api.MgmtStoreReference{
			Section:    api.MgmtConfigSectionId(r.Section),
			Name:       r.Name,
			Id:         &id,
			Field:      r.Field,
			Kind:       api.MgmtStoreReferenceKind(r.Kind),
			Rewritable: r.Rewritable,
		})
	}
	return out
}
