package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

// registerMgmtRoutes mounts authless /api/v1/mgmt.
// Wizard is live via mgmt.Service. Dashboard stats are live via the
// generated wrapper (S2). Global Logger GET is live via OpenAPI wrapper when
// liveLogs is true; else empty-safe GET fallbacks.
// File Explorer is live via OpenAPI wrapper + mgmtfiles when w != nil.
// Signatures catalog is live via OpenAPI wrapper + mgmtsignatures (S2/S4/S5).
// DELETE /logs* always stay empty-safe no-ops. Config routes live.
func registerMgmtRoutes(r chi.Router, svc *mgmt.Service, w *api.ServerInterfaceWrapper, cfg *config.Config, logger *zap.Logger, liveLogs bool) {
	if svc == nil {
		svc, _ = mgmt.New("")
	}
	env := mgmtRouteEnv{svc: svc, cfg: cfg, logger: logger}

	r.Route("/mgmt", func(r chi.Router) {
		r.Use(env.mgmtCSRFGuard)
		r.Use(env.requireJSONOnMutations)

		if w != nil {
			r.Get("/dashboard/stats", w.GetMgmtDashboardStats)
			r.Get("/scenarios", w.ListMgmtScenarios)
			r.Get("/scenarios/{scenarioId}", w.GetMgmtScenario)
			r.Get("/scenarios/{scenarioId}/components/{section}", w.ListMgmtScenarioComponents)
			r.Post("/scenarios/{scenarioId}/components/{section}/validate", w.PostMgmtScenarioComponentValidate)
			r.Get("/scenarios/{scenarioId}/components/{section}/{componentId}", w.GetMgmtScenarioComponent)
		} else {
			r.Get("/dashboard/stats", mgmtNotImplemented)
		}
		r.Get("/wizard/draft", func(w http.ResponseWriter, req *http.Request) {
			d, err := svc.GetWizardDraft(req.Context())
			if err != nil {
				writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, d)
		})
		r.Put("/wizard/draft", func(w http.ResponseWriter, req *http.Request) {
			var in mgmt.WizardDraft
			if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
				writeMgmtError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
				return
			}
			d, err := svc.PutWizardDraft(req.Context(), in)
			if errors.Is(err, mgmt.ErrConflict) {
				writeMgmtError(w, http.StatusConflict, "conflict", "version mismatch")
				return
			}
			if err != nil {
				writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, d)
		})
		if liveLogs && w != nil {
			r.Get("/logs", w.ListMgmtLogs)
			r.Get("/logs/{mgmtLogId}", w.GetMgmtLog)
		} else {
			r.Get("/logs", mgmtListLogsEmpty)
			r.Get("/logs/{mgmtLogId}", mgmtGetLogEmpty)
		}
		r.Delete("/logs", mgmtDeleteLogsBulkEmpty)
		r.Delete("/logs/{mgmtLogId}", mgmtDeleteLogEmpty)

		r.Get("/config/kcaddy", env.handleGetKcaddyConfig)
		r.Put("/config/kcaddy", env.handlePutKcaddyConfig)
		r.Post("/config/validate", env.handlePostValidate)
		r.Post("/config/control/{action}", env.handlePostControl)
		r.Get("/config/processes", env.handleGetProcesses)
		r.Get("/config/catalog", env.handleGetConfigCatalog)
		r.Get("/config/starters", env.handleListConfigStarters)
		r.Get("/config/starters/{id}/variables", env.handleGetConfigStarterVariables)
		r.Post("/config/starters/{id}/render", env.handlePostConfigStarterRender)
		registerEngagementRoutes(r, env)

		if w != nil {
			r.Get("/files/roots", w.ListMgmtFileRoots)
			r.Get("/files", w.ListMgmtFiles)
			r.Delete("/files", w.DeleteMgmtFile)
			r.Get("/files/content", w.GetMgmtFileContent)
			r.Put("/files/content", w.PutMgmtFileContent)
			r.Post("/files/entries", w.CreateMgmtFileEntry)
			r.Post("/files/upload", w.UploadMgmtFile)
			r.Post("/files/duplicate", w.DuplicateMgmtFile)
			r.Post("/files/move", w.MoveMgmtFile)
		} else {
			r.Get("/files", mgmtNotImplemented)
			r.Get("/files/content", mgmtNotImplemented)
		}

		if w != nil {
			r.Get("/signatures", w.ListMgmtSignatures)
			r.Post("/signatures", w.CreateMgmtSignature)
			r.Get("/signatures/honeypot", w.GetMgmtSignatureHoneypot)
			r.Post("/signatures/materialize", w.MaterializeMgmtSignatures)
			r.Get("/signatures/materialize/status", w.GetMgmtSignatureMaterializeStatus)
			r.Get("/signatures/export", w.ExportMgmtSignatures)
			r.Post("/signatures/import", w.ImportMgmtSignatures)
			r.Post("/signatures/ingest", w.IngestMgmtSignatures)
			r.Get("/signatures/sources", w.ListMgmtSignatureSources)
			r.Post("/signatures/sources/apply", w.ApplyMgmtSignatureModules)
			r.Post("/signatures/sources/{sourceId}/refresh", w.RefreshMgmtSignatureSource)
			r.Get("/signatures/{signatureId}/events", w.ListMgmtSignatureEvents)
			r.Get("/signatures/{signatureId}", w.GetMgmtSignature)
			r.Patch("/signatures/{signatureId}", w.PatchMgmtSignature)
			r.Delete("/signatures/{signatureId}", w.DeleteMgmtSignature)
			r.Get("/signatures/{signatureId}/export", w.ExportMgmtSignature)
		} else {
			r.Get("/signatures", mgmtNotImplemented)
		}
	})
}

func mgmtNotImplemented(w http.ResponseWriter, _ *http.Request) {
	writeMgmtError(w, http.StatusNotImplemented, "not_implemented", "mgmt API stub — not yet implemented")
}

func writeMgmtError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

// mgmtListLogsEmpty — GET /mgmt/logs → 200 { data: [], next_cursor: null }.
func mgmtListLogsEmpty(w http.ResponseWriter, _ *http.Request) {
	writeAPIJSON(w, http.StatusOK, api.MgmtLogList{
		Data:       []api.MgmtLog{},
		NextCursor: nil,
	})
}

// mgmtGetLogEmpty — GET /mgmt/logs/{mgmtLogId} → 404 (no fabricated detail).
func mgmtGetLogEmpty(w http.ResponseWriter, _ *http.Request) {
	writeAPIError(w, http.StatusNotFound, "not_found", "Mgmt log not found")
}

// mgmtDeleteLogEmpty — DELETE /mgmt/logs/{mgmtLogId} → 204 idempotent no-op (soft-delete verb only).
func mgmtDeleteLogEmpty(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// mgmtDeleteLogsBulkEmpty — DELETE /mgmt/logs → 200 { deleted_count: 0 } until soft-delete SQL.
func mgmtDeleteLogsBulkEmpty(w http.ResponseWriter, r *http.Request) {
	var body api.BulkIdRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, api.BulkDeleteResult{DeletedCount: 0})
}
