package httpapi

import (
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/webui"
)

// DevConsoleHandler returns the handler served on the opt-in DEV console
// listener (dev_console.bind). api must be the handler serving the main
// listener: API, probe and metrics requests are passed to it unchanged, so both
// listeners share one router, one mgmt.Service and one engagement hub. Every
// other request is answered from the embedded DEV console build (webui.DistNext).
func (s *Server) DevConsoleHandler(api http.Handler) http.Handler {
	sub, err := fs.Sub(webui.DistNext, "distnext")
	if err != nil {
		panic("webui embed (dev console): " + err.Error())
	}
	spa := spaHandler(sub)

	// The metrics path is only routed on the main router when metrics are
	// enabled; when disabled it is an ordinary SPA path on both listeners.
	metricsPath := ""
	if s.cfg.Observability.Metrics.Enabled {
		metricsPath = s.cfg.Observability.Metrics.Path
	}

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if devConsoleDelegates(req.URL.Path, metricsPath) {
			api.ServeHTTP(w, req)
			return
		}
		spa.ServeHTTP(w, req)
	})
}

// devConsoleDelegates reports whether the DEV console listener hands p to the
// main router instead of serving the DEV console build.
func devConsoleDelegates(p, metricsPath string) bool {
	if strings.HasPrefix(p, "/api/") {
		return true
	}
	switch p {
	case "/livez", "/healthz", "/readyz":
		return true
	}
	return metricsPath != "" && p == metricsPath
}

// listenDevConsole binds the DEV console listener when dev_console.bind is
// set. It returns (nil, nil, nil) when the option is unset: no listener, no
// port. A bind failure, or a bound address that breaks the loopback rule, is
// returned, never logged and skipped, so Run aborts before any server starts
// serving.
func (s *Server) listenDevConsole(api http.Handler) (*http.Server, net.Listener, error) {
	addr := s.cfg.DevConsoleAddress()
	if addr == "" {
		return nil, nil, nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("dev console listen %s: %w", addr, err)
	}
	// Config validation trusts a name such as "localhost" to be loopback;
	// check the address really bound before anything is served on it.
	if err := s.cfg.CheckDevConsoleBoundAddr(ln.Addr()); err != nil {
		_ = ln.Close()
		return nil, nil, fmt.Errorf("dev console listen %s: %w", addr, err)
	}
	return &http.Server{
		Handler:           s.DevConsoleHandler(api),
		ReadHeaderTimeout: 5 * time.Second,
	}, ln, nil
}
