// Package httpapi provides the Chi HTTP server for probes and metrics.
package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	"github.com/3a9f6a8896/kcaddy2/app/core"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/agentws"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/portal"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/ws"
	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	adminengagement "github.com/3a9f6a8896/kcaddy2/app/services/admin/engagement"
	adminlogs "github.com/3a9f6a8896/kcaddy2/app/services/admin/logs"
	adminsettings "github.com/3a9f6a8896/kcaddy2/app/services/admin/settings"
	adminusers "github.com/3a9f6a8896/kcaddy2/app/services/admin/users"
	"github.com/3a9f6a8896/kcaddy2/app/services/agents"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/3a9f6a8896/kcaddy2/app/services/framework"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtsignatures"
	"github.com/3a9f6a8896/kcaddy2/app/services/profile"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/workers"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

// Server serves HTTP probes, metrics, and the OpenAPI contract under /api/v1.
type Server struct {
	cfg           *config.Config
	logger        *zap.Logger
	http          *http.Server
	db            *store.DB // nil = memory mode
	hub           *ws.Hub
	agentRegistry *agentws.AgentRegistry
	manifest      *framework.Manifest

	auth            port.Auth
	apiKeys         port.APIKeys
	profile         *profile.Service
	adminSettings   *adminsettings.Service
	adminUsers      *adminusers.Service
	adminEngagement *adminengagement.Service
	adminLogs       *adminlogs.Service
	mgmt            *mgmt.Service
	globalLogger    *globallogger.Service
	mgmtFiles       *mgmtfiles.Service
	signatures      *mgmtsignatures.Service
}

// New constructs a Server in memory mode (DATABASE_URL not set).
func New(cfg *config.Config, logger *zap.Logger) *Server {
	logger.Warn("storage=memory (set DATABASE_URL for persistent mode)")
	hub := ws.Default()
	audit.SetDefault(audit.NewMemoryRecorder())
	wireAuditHook(nil)
	m, _ := framework.Load()
	mgmtSvc, err := newMgmtService(nil)
	if err != nil {
		logger.Warn("mgmt service init failed; using empty", zap.Error(err))
		mgmtSvc, _ = mgmt.New(os.TempDir())
	}
	gl := newGlobalLoggerService()
	return &Server{
		cfg:             cfg,
		logger:          logger,
		hub:             hub,
		agentRegistry:   newAgentRegistry(logger, nil),
		manifest:        m,
		auth:            core.Bootstrap(nil).Auth,
		apiKeys:         core.Bootstrap(nil).APIKeys,
		profile:         profile.NewService(),
		adminSettings:   adminsettings.NewService(),
		adminUsers:      adminusers.NewService(),
		adminEngagement: adminengagement.NewService(),
		adminLogs:       adminlogs.NewService(), // notifier injected at DB level only
		mgmt:            mgmtSvc,
		globalLogger:    gl,
		mgmtFiles:       newMgmtFilesService(cfg, logger),
		signatures:      newSignaturesService(nil, gl),
	}
}

// NewWithManifest constructs a memory-mode Server with an injected manifest (for testing).
func NewWithManifest(cfg *config.Config, logger *zap.Logger, m *framework.Manifest) *Server {
	s := New(cfg, logger)
	s.manifest = m
	return s
}

// NewWithMgmt constructs a Server with an injected mgmt.Service (tests).
func NewWithMgmt(cfg *config.Config, logger *zap.Logger, mgmtSvc *mgmt.Service) *Server {
	s := New(cfg, logger)
	if mgmtSvc != nil {
		s.mgmt = mgmtSvc
	}
	return s
}

// WithGlobalLogger injects a Global Logger service (tests / custom wiring).
func (s *Server) WithGlobalLogger(svc *globallogger.Service) *Server {
	if s != nil {
		s.globalLogger = svc
	}
	return s
}

// WithMgmtFiles injects the mgmt file explorer service (tests / custom wiring).
func (s *Server) WithMgmtFiles(svc *mgmtfiles.Service) *Server {
	if s != nil {
		s.mgmtFiles = svc
	}
	return s
}

// WithSignatures injects the signatures catalog service (tests / custom wiring).
func (s *Server) WithSignatures(svc *mgmtsignatures.Service) *Server {
	if s != nil {
		s.signatures = svc
	}
	return s
}

// Signatures returns the catalog service (serve wires River handlers from it).
func (s *Server) Signatures() *mgmtsignatures.Service {
	if s == nil {
		return nil
	}
	return s.signatures
}

// NewWithStore constructs a Server backed by PostgreSQL.
// result carries the resolved config path for startup disk→DB sync.
func NewWithStore(cfg *config.Config, result *config.LoadResult, logger *zap.Logger, db *store.DB) *Server {
	logger.Info("storage=postgres")
	hub := ws.Default()
	audit.SetDefault(audit.NewDBRecorder(db))
	wireAuditHook(db)
	m, _ := framework.Load()
	mgmtSvc, err := newMgmtService(db)
	if err != nil {
		logger.Warn("mgmt service init failed; using temp", zap.Error(err))
		mgmtSvc, _ = mgmt.NewWithDB(os.TempDir(), db)
	}
	gl := newGlobalLoggerService()
	return &Server{
		cfg:             cfg,
		logger:          logger,
		db:              db,
		hub:             hub,
		agentRegistry:   newAgentRegistry(logger, db),
		manifest:        m,
		auth:            core.Bootstrap(db).Auth,
		apiKeys:         core.Bootstrap(db).APIKeys,
		profile:         profile.NewDBService(db, hub),
		adminSettings:   adminsettings.NewDBService(db, result, hub),
		adminUsers:      adminusers.NewDBService(db, hub),
		adminEngagement: adminengagement.NewDBService(db, hub),
		adminLogs:       adminlogs.NewDBService(db, hub),
		mgmt:            mgmtSvc,
		globalLogger:    gl,
		mgmtFiles:       newMgmtFilesService(cfg, logger),
		signatures:      newSignaturesService(db, gl),
	}
}

// Run starts the HTTP server and blocks until context cancel or SIGINT/SIGTERM.
func (s *Server) Run(ctx context.Context) error {
	router := s.buildRouter()

	// Opt-in DEV console (dev_console.bind): bind synchronously before any
	// server starts serving, so a failed bind aborts startup instead of
	// leaving the main listener up. Unset = no listener at all.
	devHTTP, devLn, err := s.listenDevConsole(router)
	if err != nil {
		return err
	}

	s.http = &http.Server{
		Addr:              s.cfg.Address(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 2)
	go func() {
		s.logger.Info("http server listening",
			zap.String("addr", s.cfg.Address()),
		)
		if err := s.http.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	if devHTTP != nil {
		go func() {
			s.logger.Info("dev console listening", zap.String("addr", devLn.Addr().String()))
			if err := devHTTP.Serve(devLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("dev console: %w", err)
			}
		}()
	}

	// Start portal listener on separate bind when portal module is enabled.
	var portalHTTP *http.Server
	if s.moduleEnabled("portal") {
		addr := s.cfg.PortalAddress()
		ph := portal.New(s.adminLogs, s.portalWeblogRecorder())
		portalHTTP = &http.Server{
			Addr:              addr,
			Handler:           ph.Router(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			s.logger.Info("portal listener", zap.String("addr", addr))
			if err := portalHTTP.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				s.logger.Error("portal listener error", zap.Error(err))
			}
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-errCh:
		if devHTTP != nil {
			_ = devHTTP.Close()
		}
		return fmt.Errorf("http server: %w", err)
	case <-sigCh:
		s.logger.Info("shutdown signal received")
	case <-ctx.Done():
		s.logger.Info("context cancelled")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if portalHTTP != nil {
		_ = portalHTTP.Shutdown(shutdownCtx)
	}
	if devHTTP != nil {
		_ = devHTTP.Shutdown(shutdownCtx)
	}
	if err := s.http.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}

	if s.db != nil {
		s.db.Close()
	}

	s.logger.Info("http server stopped")
	return nil
}

// portalWeblogRecorder returns a WeblogRecorder that writes portal request audit rows.
// In memory mode (db == nil) it is a no-op.
func (s *Server) portalWeblogRecorder() portal.WeblogRecorder {
	if s.db == nil {
		return nil
	}
	db := s.db
	return func(method, path string, status, durationMs int32, occurredAt time.Time) {
		_, _ = db.Q().InsertWeblog(context.Background(), gen.InsertWeblogParams{
			ID:         uuid.New(),
			Method:     method,
			Path:       path,
			StatusCode: sql.NullInt32{Int32: status, Valid: true},
			DurationMs: sql.NullInt32{Int32: durationMs, Valid: true},
			OccurredAt: occurredAt,
		})
	}
}

// Handler returns the HTTP handler for testing and mounting.
func (s *Server) Handler() http.Handler {
	return s.buildRouter()
}

func (s *Server) buildRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(actorMiddleware(s.auth))
	if s.db != nil {
		r.Use(weblogRecorder(s.db, s.auth))
	}

	r.Get("/livez", s.handleProbe)
	r.Get("/healthz", s.handleProbe)
	r.Get("/readyz", s.handleReady)

	if s.cfg.Observability.Metrics.Enabled {
		r.Handle(s.cfg.Observability.Metrics.Path, promhttp.Handler())
	}

	apiHandler := NewAPIHandler(
		s.auth,
		s.apiKeys,
		s.profile,
		s.adminSettings,
		s.adminUsers,
		s.adminEngagement,
		s.adminLogs,
	).WithConfig(s.cfg)
	apiHandler = apiHandler.WithGlobalLogger(s.globalLogger)
	apiHandler = apiHandler.WithDashboard(newDashboardService(s.mgmt, s.globalLogger))
	apiHandler = apiHandler.WithScenarios(newScenarioService(s.mgmt))
	apiHandler = apiHandler.WithSignatures(s.signatures)
	if s.mgmtFiles != nil {
		apiHandler = apiHandler.WithMgmtFiles(s.mgmtFiles)
	} else {
		apiHandler = apiHandler.WithMgmtFiles(newMgmtFilesService(s.cfg, s.logger))
	}
	tokenRL := rateLimitMiddleware(float64(s.cfg.Security.RateLimitRPS))

	r.Route("/api/v1", func(r chi.Router) {
		w := newWrapper(apiHandler)
		if s.moduleEnabled("auth") {
			if s.soloAuth() {
				registerAuthRoutesSolo(r, w)
			} else {
				registerAuthRoutes(r, w)
			}
			// Apply per-IP rate limiting to the client-credential token endpoints.
			r.With(tokenRL).Post("/auth/token", w.ExchangeClientToken)
			r.With(tokenRL).Post("/auth/token/refresh", w.RefreshClientToken)
		}
		if s.moduleEnabled("admin") {
			registerAdminRoutes(r, w)
		}
		if s.moduleEnabled("profile") {
			if s.soloAuth() {
				registerProfileRoutesSolo(r, w)
			} else {
				registerProfileRoutes(r, w)
			}
		}
		// Authless mgmt Console: Wizard via mgmt.Service; Global Logger via
		// OpenAPI wrapper + globallogger. Empty-safe GET if logger nil.
		// Always pass the wrapper so dashboard/stats stays live when DuckDB is unbound.
		registerMgmtRoutes(r, s.mgmt, w, s.cfg, s.logger, s.globalLogger != nil)
		// portal routes are on the separate portal listener (see Run).
		wsHandler := &ws.Handler{
			Hub: s.hub,
			Auth: func(req *http.Request) (string, bool) {
				token := ws.BearerFromRequest(req)
				if token == "" {
					return "", false
				}
				if _, _, _, err := s.auth.ResolveBearer(token); err != nil {
					return "", false
				}
				return token, true
			},
		}
		r.Get("/ws", wsHandler.ServeHTTP)

		agentHandler := agentws.NewHandler(s.agentRegistry)
		r.Get("/agents/ws", agentHandler.ServeHTTP)
	})

	mountWebUI(r)

	return r
}

// newAgentRegistry builds the agent WS registry. When db is non-nil, credentials
// are loaded from the Postgres agents table (token hash only). A bootstrap env
// token enrolls a row when no matching hash exists yet.
func newAgentRegistry(logger *zap.Logger, db *store.DB) *agentws.AgentRegistry {
	pepper := os.Getenv("KCADDY_AGENT_TOKEN_PEPPER")
	if pepper == "" {
		if os.Getenv("KCADDY_ENV") == "production" {
			logger.Fatal("KCADDY_AGENT_TOKEN_PEPPER must be set in production (agent token hashing)")
		}
		var err error
		pepper, err = agentproto.GenerateToken()
		if err != nil {
			logger.Fatal("agent token pepper: generate ephemeral", zap.Error(err))
		}
	}

	registry := agentws.NewRegistry(pepper)

	if db != nil {
		ctx := context.Background()
		creds, err := agents.ListCredentials(ctx, db)
		if err != nil {
			logger.Error("agent registry load from postgres failed", zap.Error(err))
		} else if len(creds) > 0 {
			registry.LoadCredentials(creds)
			logger.Info("agent registry loaded from postgres", zap.Int("count", len(creds)))
		}
	}

	if bootstrap := os.Getenv("KCADDY_AGENT_BOOTSTRAP_TOKEN"); bootstrap != "" {
		if db != nil {
			agentID, err := agents.EnrollBootstrapAgent(context.Background(), db, pepper, "bootstrap", bootstrap)
			if err != nil {
				logger.Error("agent bootstrap postgres enrollment failed", zap.Error(err))
			} else {
				logger.Info("agent bootstrap identity enrolled", zap.String("agent_id", agentID))
				creds, err := agents.ListCredentials(context.Background(), db)
				if err == nil {
					registry.LoadCredentials(creds)
				}
			}
		} else {
			agentID, err := registry.RegisterBootstrapAgent("bootstrap", bootstrap)
			if err != nil {
				logger.Error("agent bootstrap token registration failed", zap.Error(err))
			} else {
				logger.Info("agent bootstrap identity registered", zap.String("agent_id", agentID))
			}
		}
	}

	return registry
}

func (s *Server) soloAuth() bool {
	if s.cfg == nil {
		return false
	}
	return s.cfg.AuthMode == config.AuthModeSolo
}

// moduleEnabled reports true when the named module should have routes registered.
// A nil manifest (e.g. load failure) is treated as "all enabled" so the server
// remains functional even if the manifest file is missing.
func (s *Server) moduleEnabled(name string) bool {
	if s.manifest == nil {
		return true
	}
	return s.manifest.ModuleEnabled(name)
}

func wireAuditHook(db *store.DB) {
	audit.SetAfterRecord(func(eventID, category string) {
		ws.BroadcastRowAppend("events", eventID)
		if db != nil {
			workers.FanoutWebhooks(context.Background(), db, category)
		}
	})
}

func (s *Server) handleProbe(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ready",
			"storage": "memory",
		})
		return
	}

	pingCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := s.db.Ping(pingCtx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status":  "unavailable",
			"storage": "postgres",
			"error":   "database ping failed",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ready",
		"storage": "postgres",
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func newMgmtService(db *store.DB) (*mgmt.Service, error) {
	cfgPath, err := mgmt.ResolveKcaddyConfigPath()
	if err != nil {
		return nil, err
	}
	caddy := caddydclient.New()
	if db != nil {
		return mgmt.NewWithDBAndConfig("", cfgPath, caddy, db)
	}
	return mgmt.NewWithConfigPath("", cfgPath, caddy)
}
