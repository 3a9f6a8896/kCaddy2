package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/3a9f6a8896/kcaddy2/app/services/engagement"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

// engagementHub lazily builds the engagement Manager on first /mgmt/engagements* request,
// so servers that never touch engagements never write engagement state.
type engagementHub struct {
	once sync.Once
	mgr  *engagement.Manager
	err  error
}

func (h *engagementHub) manager(svc *mgmt.Service) (*engagement.Manager, error) {
	h.once.Do(func() {
		h.mgr, h.err = newEngagementManager(svc.ConfigPath())
	})
	return h.mgr, h.err
}

// newEngagementManager keeps engagement state under KCADDY_ROOT, else the user state dir.
func newEngagementManager(defaultConfig string) (*engagement.Manager, error) {
	base := strings.TrimSpace(os.Getenv("KCADDY_ROOT"))
	state := strings.TrimSpace(os.Getenv("XDG_STATE_HOME"))
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		state = filepath.Join(home, ".local", "state")
	}
	if base == "" {
		base = filepath.Join(state, "kcaddy", "mgmt")
	}
	// Sockets live outside KCADDY_ROOT (never /tmp) to stay under the sun_path limit.
	run := filepath.Join(state, "kcaddy", "eng")
	return engagement.NewManager(engagement.Options{
		StatePath:      filepath.Join(base, "engagements.json"),
		DefaultConfig:  defaultConfig,
		EngagementsDir: filepath.Join(base, "engagements"),
		RunDir:         run,
	})
}

type engagementEnv struct {
	mgmtRouteEnv
	hub *engagementHub
}

func (e engagementEnv) mgr(w http.ResponseWriter) *engagement.Manager {
	m, err := e.hub.manager(e.svc)
	if err != nil {
		writeMgmtError(w, http.StatusInternalServerError, "internal", "engagement store unavailable: "+err.Error())
		return nil
	}
	return m
}

func (e engagementEnv) controlAllowed(w http.ResponseWriter) bool {
	if e.cfg != nil && !e.cfg.MgmtControlBindAllows() {
		writeMgmtError(w, http.StatusForbidden, "mgmt_control_bind_required",
			"engagement changes require loopback server.host or server.allow_public_mgmt_control: true")
		return false
	}
	return true
}

func writeEngagementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, engagement.ErrNotFound):
		writeMgmtError(w, http.StatusNotFound, "not_found", "engagement not found")
	case errors.Is(err, engagement.ErrInvalidName), errors.Is(err, engagement.ErrSocketPath):
		writeMgmtError(w, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, engagement.ErrHasProcess), errors.Is(err, engagement.ErrSocketTaken),
		errors.Is(err, engagement.ErrConfigMismatch), errors.Is(err, engagement.ErrNoProcess):
		writeMgmtError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, engagement.ErrUnreachable):
		writeMgmtError(w, http.StatusBadGateway, "daemon_unreachable", err.Error())
	default:
		writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

// scoped runs h with a mgmtRouteEnv bound to the engagement's config and daemon client.
func (e engagementEnv) scoped(h func(mgmtRouteEnv) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m := e.mgr(w)
		if m == nil {
			return
		}
		client, eng, err := m.Client(chi.URLParam(r, "engagementId"))
		if err != nil {
			writeEngagementError(w, err)
			return
		}
		env := e.mgmtRouteEnv
		env.svc = e.svc.ForEngagement(eng.ConfigPath, client)
		h(env)(w, r)
	}
}

func (e engagementEnv) handleList(w http.ResponseWriter, r *http.Request) {
	m := e.mgr(w)
	if m == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": m.List(r.Context())})
}

func (e engagementEnv) handleGet(w http.ResponseWriter, r *http.Request) {
	m := e.mgr(w)
	if m == nil {
		return
	}
	v, err := m.Get(r.Context(), chi.URLParam(r, "engagementId"))
	if err != nil {
		writeEngagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type nameBody struct {
	Name string `json:"name"`
}

func (e engagementEnv) handleCreate(w http.ResponseWriter, r *http.Request) {
	if !e.controlAllowed(w) {
		return
	}
	m := e.mgr(w)
	if m == nil {
		return
	}
	var body nameBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeMgmtError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	created, err := m.Create(body.Name)
	if err != nil {
		writeEngagementError(w, err)
		return
	}
	e.audit("engagement_create", r, zap.String("engagement_id", created.ID))
	v, err := m.Get(r.Context(), created.ID)
	if err != nil {
		writeEngagementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (e engagementEnv) handleRename(w http.ResponseWriter, r *http.Request) {
	if !e.controlAllowed(w) {
		return
	}
	m := e.mgr(w)
	if m == nil {
		return
	}
	var body nameBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeMgmtError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	id := chi.URLParam(r, "engagementId")
	if _, err := m.Rename(id, body.Name); err != nil {
		writeEngagementError(w, err)
		return
	}
	e.audit("engagement_rename", r, zap.String("engagement_id", id))
	v, err := m.Get(r.Context(), id)
	if err != nil {
		writeEngagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type processBody struct {
	Mode       string `json:"mode"` // spawn | attach
	SocketPath string `json:"socket_path"`
	CaddyPath  string `json:"caddy_path"`
}

func (e engagementEnv) handleConnectProcess(w http.ResponseWriter, r *http.Request) {
	if !e.controlAllowed(w) {
		return
	}
	m := e.mgr(w)
	if m == nil {
		return
	}
	var body processBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeMgmtError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	id := chi.URLParam(r, "engagementId")
	var (
		v   engagement.View
		err error
	)
	switch body.Mode {
	case "spawn":
		v, err = m.Spawn(r.Context(), id, body.CaddyPath)
	case "attach":
		v, err = m.Attach(r.Context(), id, body.SocketPath)
	default:
		writeMgmtError(w, http.StatusBadRequest, "bad_request", `mode must be "spawn" or "attach"`)
		return
	}
	if err != nil {
		writeEngagementError(w, err)
		return
	}
	e.audit("engagement_process_"+body.Mode, r, zap.String("engagement_id", id))
	writeJSON(w, http.StatusOK, v)
}

// handleKillProcess kills a spawned daemon, or detaches an attached one.
func (e engagementEnv) handleKillProcess(w http.ResponseWriter, r *http.Request) {
	if !e.controlAllowed(w) {
		return
	}
	m := e.mgr(w)
	if m == nil {
		return
	}
	id := chi.URLParam(r, "engagementId")
	v, action, err := m.Kill(r.Context(), id)
	if err != nil {
		writeEngagementError(w, err)
		return
	}
	e.audit("engagement_process_"+action, r, zap.String("engagement_id", id))
	writeJSON(w, http.StatusOK, map[string]any{"action": action, "engagement": v})
}

func (e engagementEnv) audit(action string, r *http.Request, fields ...zap.Field) {
	if e.logger == nil {
		return
	}
	base := []zap.Field{zap.String("action", action), zap.String("remote_ip", clientIP(r)), zap.Time("at", nowUTC())}
	e.logger.Info("mgmt audit", append(base, fields...)...)
}

func registerEngagementRoutes(r chi.Router, env mgmtRouteEnv) {
	ee := engagementEnv{mgmtRouteEnv: env, hub: &engagementHub{}}
	r.Get("/engagements", ee.handleList)
	r.Post("/engagements", ee.handleCreate)
	r.Get("/engagements/{engagementId}", ee.handleGet)
	r.Patch("/engagements/{engagementId}", ee.handleRename)
	r.Post("/engagements/{engagementId}/process", ee.handleConnectProcess)
	r.Delete("/engagements/{engagementId}/process", ee.handleKillProcess)
	r.Post("/engagements/{engagementId}/control/{action}", ee.scoped(func(e mgmtRouteEnv) http.HandlerFunc { return e.handlePostControl }))
	r.Get("/engagements/{engagementId}/processes", ee.scoped(func(e mgmtRouteEnv) http.HandlerFunc { return e.handleGetProcesses }))
	r.Get("/engagements/{engagementId}/config/kcaddy", ee.scoped(func(e mgmtRouteEnv) http.HandlerFunc { return e.handleGetKcaddyConfig }))
	r.Put("/engagements/{engagementId}/config/kcaddy", ee.scoped(func(e mgmtRouteEnv) http.HandlerFunc { return e.handlePutKcaddyConfig }))
	r.Post("/engagements/{engagementId}/config/validate", ee.scoped(func(e mgmtRouteEnv) http.HandlerFunc { return e.handlePostValidate }))

	// Scenario store: static literals before {param} routes. Mutations pass
	// storeMutationGuard; every POST, PUT and PATCH body is capped by storeBodyLimit.
	const scenarios = "/engagements/{engagementId}/scenarios"
	const scenario = scenarios + "/{scenarioName}"
	const component = scenario + "/components/{section}/{componentId}"
	const templates = "/engagements/{engagementId}/templates"
	const template = templates + "/{section}/{templateName}"
	body := r.With(storeBodyLimit)
	del := r.With(ee.storeMutationGuard)
	mut := r.With(ee.storeMutationGuard, storeBodyLimit)

	r.Get(scenarios, ee.handleListScenarios)
	mut.Post(scenarios, ee.handleCreateScenario)
	body.Post(scenarios+"/validate", ee.handleValidateScenario)
	mut.Post(scenarios+"/adopt", ee.handleAdoptScenario)
	r.Get(scenario, ee.handleGetScenario)
	mut.Put(scenario, ee.handlePutScenario)
	mut.Patch(scenario, ee.handleRenameScenario)
	del.Delete(scenario, ee.handleDeleteScenario)
	mut.Post(scenario+"/activate", ee.handleActivateScenario)

	r.Get(scenario+"/components", ee.handleListComponents)
	mut.Post(scenario+"/components/{section}", ee.handleCreateComponent)
	body.Post(scenario+"/components/{section}/validate", ee.handleValidateComponent)
	r.Get(component, ee.handleGetComponent)
	mut.Put(component, ee.handlePutComponent)
	del.Delete(component, ee.handleDeleteComponent)
	mut.Post(component+"/disable", ee.handleDisableComponent)

	r.Get(templates, ee.handleListTemplates)
	mut.Post(templates+"/{section}", ee.handleCreateTemplate)
	body.Post(templates+"/{section}/validate", ee.handleValidateTemplate)
	r.Get(template, ee.handleGetTemplate)
	mut.Put(template, ee.handlePutTemplate)
	del.Delete(template, ee.handleDeleteTemplate)
	mut.Post(template+"/enable", ee.handleEnableTemplate)
}
