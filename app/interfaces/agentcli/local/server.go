package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/uds"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// Version is the kcaddy-agent build version reported on /local/v1/version. Kept as
// a package variable so it can be overridden at build time once real
// versioning lands.
var Version = "v0.1.0"

var startedAt = time.Now()

// shutdownTimeout bounds graceful shutdown of the local control server.
const shutdownTimeout = 5 * time.Second

// Server serves the local-only /local/v1/* control API over a Unix domain
// socket. It is a second, isolated net.Listener + http.Server lifecycle —
// : reuse of the "second server" lifecycle pattern only, never
// the Portal unauthenticated-TCP trust model.
type Server struct {
	http   *http.Server
	logger *zap.Logger
}

// NewServer builds the local control server (router only; no listener bound
// yet — call Serve to bind and run).
func NewServer(logger *zap.Logger) *Server {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Server{
		http: &http.Server{
			Handler:           Router(),
			ReadHeaderTimeout: 5 * time.Second,
		},
		logger: logger,
	}
}

// Router returns the Chi router mounting /local/v1/health|version|status.
func Router() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)

	r.Route("/local/v1", func(r chi.Router) {
		r.Get("/health", handleHealth)
		r.Get("/version", handleVersion)
		r.Get("/status", handleStatus)
	})
	return r
}

// Serve binds the UDS socket at path (via Listen, enforcing the
// unlink-before-listen and mode policy) and serves the local control API
// until ctx is cancelled or an unrecoverable listener error occurs. If
// enforcePeerUID is true, connecting peers must share this process's UID
// (SO_PEERCRED) where supported by the platform.
func (s *Server) Serve(ctx context.Context, path string, enforcePeerUID bool) error {
	ln, err := Listen(path)
	if err != nil {
		return err
	}

	var guarded net.Listener = ln
	if enforcePeerUID {
		guarded = uds.WrapPeerCred(ln, zapPeerLogger{s.logger})
	} else if !uds.PeerCredSupported {
		s.logger.Warn("SO_PEERCRED enforcement unavailable on this platform; relying on socket/directory mode only")
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("local control listener started", zap.String("path", path))
		if err := s.http.Serve(guarded); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("local control server: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.http.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("local control server shutdown: %w", err)
	}
	s.logger.Info("local control listener stopped")
	return nil
}

// zapPeerLogger adapts *zap.Logger to uds.Logger.
type zapPeerLogger struct {
	l *zap.Logger
}

func (z zapPeerLogger) Warn(msg string, err error) {
	z.l.Warn(msg, zap.Error(err))
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": Version})
}

func handleStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"version":        Version,
		"pid":            os.Getpid(),
		"uptime_seconds": int(time.Since(startedAt).Seconds()),
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
