package httpapi

import (
	"net/http"

	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtdashboard"
)

func newDashboardService(mgmtSvc *mgmt.Service, logs *globallogger.Service) *mgmtdashboard.Service {
	deps := mgmtdashboard.Deps{}
	if mgmtSvc != nil {
		deps.Config = mgmtSvc
		deps.Processes = mgmtSvc
	}
	if logs != nil {
		deps.Logs = logs
	}
	return mgmtdashboard.New(deps)
}

// GetMgmtDashboardStats handles GET /api/v1/mgmt/dashboard/stats.
// decode → validate → service → render. Counts are not log bodies (R2); no gate.
func (h *APIHandler) GetMgmtDashboardStats(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.dashboard == nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load dashboard stats")
		return
	}
	stats, err := h.dashboard.Stats(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "failed to load dashboard stats")
		return
	}
	writeAPIJSON(w, http.StatusOK, stats)
}
