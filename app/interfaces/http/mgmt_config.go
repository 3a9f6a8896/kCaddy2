package httpapi

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

type mgmtRouteEnv struct {
	svc    *mgmt.Service
	cfg    *config.Config
	logger *zap.Logger
}

// mgmtLoopbackHTTPHost reports whether hostport is a loopback hostname.
// Port is ignored so Cursor Cloud / SSH natting of :7770 can present
// Host: 127.0.0.1:<ephemeral> while still rejecting DNS-rebinding Hosts.
func mgmtLoopbackHTTPHost(hostport string) bool {
	return mgmtLoopbackName(mgmtHostName(hostport))
}

func mgmtHostName(hostport string) string {
	hostport = strings.TrimSpace(hostport)
	if hostport == "" {
		return ""
	}
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return strings.Trim(hostport, "[]")
	}
	return host
}

func mgmtLoopbackName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if strings.EqualFold(name, "localhost") {
		return true
	}
	ip := net.ParseIP(name)
	return ip != nil && ip.IsLoopback()
}

func mgmtHostAllowed(r *http.Request) bool {
	return mgmtLoopbackHTTPHost(r.Host)
}

func mgmtOriginAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return false
	}
	return mgmtLoopbackName(u.Hostname())
}

// mgmtCSRFGuard enforces Host/Origin loopback policy (R11/P11).
// Loopback hostnames are accepted on any port (Cloud/SSH natting);
// non-loopback Hosts and Origins stay 403.
func (e mgmtRouteEnv) mgmtCSRFGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !mgmtHostAllowed(r) || !mgmtOriginAllowed(r) {
			writeMgmtError(w, http.StatusForbidden, "forbidden", "mgmt request blocked by Host/Origin policy")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (e mgmtRouteEnv) requireJSONOnMutations(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
			if ct != "" && !strings.HasPrefix(ct, "application/json") {
				if allowsMgmtMultipartUpload(r.Method, r.URL.Path, ct) {
					break
				}
				writeMgmtError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "application/json required")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// allowsMgmtMultipartUpload is the route-scoped carve-out for POST /mgmt/files/upload
// (OpenAPI multipart contract); all other mutations stay application/json-only.
func allowsMgmtMultipartUpload(method, path, contentType string) bool {
	if method != http.MethodPost {
		return false
	}
	if !strings.HasSuffix(path, "/mgmt/files/upload") {
		return false
	}
	return strings.HasPrefix(contentType, "multipart/form-data")
}

func (e mgmtRouteEnv) handleGetKcaddyConfig(w http.ResponseWriter, r *http.Request) {
	doc, err := e.svc.ReadConfig(r.Context())
	if err != nil {
		writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (e mgmtRouteEnv) handlePutKcaddyConfig(w http.ResponseWriter, r *http.Request) {
	if e.cfg != nil && !e.cfg.MgmtControlBindAllows() {
		writeMgmtError(w, http.StatusForbidden, "mgmt_control_bind_required",
			"config write requires loopback server.host or server.allow_public_mgmt_control: true (PL-056)")
		return
	}
	var body api.KcaddyConfigWrite
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeMgmtError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	doc, err := e.svc.WriteConfig(r.Context(), body.Content, body.IfMatchSha256)
	if errors.Is(err, mgmt.ErrConfigConflict) {
		writeMgmtError(w, http.StatusConflict, "conflict", "if_match_sha256 required or stale")
		return
	}
	if errors.Is(err, mgmt.ErrConfigEmpty) || errors.Is(err, mgmt.ErrConfigOversize) || errors.Is(err, mgmt.ErrConfigInvalid) {
		writeMgmtError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err != nil {
		writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	e.auditConfigWrite(r, doc)
	writeJSON(w, http.StatusOK, doc)
}

func (e mgmtRouteEnv) handlePostValidate(w http.ResponseWriter, r *http.Request) {
	var body api.ConfigValidateRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeMgmtError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
	}
	var content *string
	if body.Content != nil {
		content = body.Content
	}
	result, err := e.svc.ValidateConfig(r.Context(), content)
	if errors.Is(err, mgmt.ErrConfigOversize) {
		writeMgmtError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err != nil {
		writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (e mgmtRouteEnv) handlePostControl(w http.ResponseWriter, r *http.Request) {
	if e.cfg != nil && !e.cfg.MgmtControlBindAllows() {
		writeMgmtError(w, http.StatusForbidden, "mgmt_control_bind_required",
			"config control requires loopback server.host or server.allow_public_mgmt_control: true (PL-056)")
		return
	}
	action := chi.URLParam(r, "action")
	switch action {
	case "reload", "restart", "stop", "start":
	default:
		writeMgmtError(w, http.StatusBadRequest, "bad_request", "unknown control action")
		return
	}
	var req api.ConfigControlRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeMgmtError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
	}
	result, err := e.svc.Control(r.Context(), action, req)
	if errors.Is(err, mgmt.ErrCaddyUnreachable) || errors.Is(err, caddydclient.ErrUnreachable) {
		writeMgmtError(w, http.StatusBadGateway, "daemon_unreachable", "kcaddyd not reachable on caddyd.sock")
		return
	}
	var httpErr *caddydclient.HTTPError
	if errors.As(err, &httpErr) {
		status := http.StatusInternalServerError
		if httpErr.StatusCode == http.StatusConflict {
			status = http.StatusConflict
		}
		e.auditControl(r, action, result)
		writeJSON(w, status, result)
		return
	}
	if err != nil {
		writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	e.auditControl(r, action, result)
	writeJSON(w, http.StatusOK, result)
}

func (e mgmtRouteEnv) handleGetProcesses(w http.ResponseWriter, r *http.Request) {
	list, err := e.svc.ListProcesses(r.Context())
	if errors.Is(err, mgmt.ErrCaddyUnreachable) || errors.Is(err, caddydclient.ErrUnreachable) {
		writeMgmtError(w, http.StatusBadGateway, "daemon_unreachable", "kcaddyd not reachable on caddyd.sock")
		return
	}
	if err != nil {
		writeMgmtError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (e mgmtRouteEnv) auditConfigWrite(r *http.Request, doc api.KcaddyConfigDocument) {
	if e.logger == nil {
		return
	}
	fields := []zap.Field{
		zap.String("action", "config_write"),
		zap.String("remote_ip", clientIP(r)),
		zap.Time("at", nowUTC()),
		zap.String("path", doc.Path),
	}
	if doc.Sha256 != nil {
		fields = append(fields, zap.String("config_sha256", *doc.Sha256))
	}
	e.logger.Info("mgmt audit", fields...)
}

func (e mgmtRouteEnv) auditControl(r *http.Request, action string, result api.ConfigControlResult) {
	if e.logger == nil {
		return
	}
	fields := []zap.Field{
		zap.String("action", "control_"+action),
		zap.String("remote_ip", clientIP(r)),
		zap.Time("at", nowUTC()),
		zap.Bool("ok", result.Ok),
		zap.String("state", string(result.State)),
	}
	if result.ConfigSha256 != nil {
		fields = append(fields, zap.String("config_sha256", *result.ConfigSha256))
	}
	e.logger.Info("mgmt audit", fields...)
}

func clientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if i := strings.Index(xff, ","); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return xff
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i >= 0 {
		return host[:i]
	}
	return host
}

func nowUTC() time.Time {
	return time.Now().UTC()
}
