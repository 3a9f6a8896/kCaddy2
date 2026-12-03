package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/webui"
	"github.com/go-chi/chi/v5"
)

// mountWebUI serves the embedded Console SPA after API/probe routes. Unmatched
// GET/HEAD requests fall back to index.html; /api and probe paths are never
// registered here (they are mounted earlier on the same router).
func mountWebUI(r chi.Router) {
	sub, err := fs.Sub(webui.Dist, "dist")
	if err != nil {
		panic("webui embed: " + err.Error())
	}
	spa := spaHandler(sub)

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		// Never SPA-fallback API (or future /api) misses — those stay 404.
		if strings.HasPrefix(req.URL.Path, "/api/") {
			http.NotFound(w, req)
			return
		}
		spa.ServeHTTP(w, req)
	})
}

// spaHandler serves a built SPA from fsys: GET/HEAD of an existing file returns
// it, any other GET/HEAD falls back to index.html, and other methods are 404.
// Shared by the main Console (mountWebUI) and the DEV console listener.
func spaHandler(fsys fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(fsys))

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		p := strings.TrimPrefix(path.Clean(req.URL.Path), "/")
		if p != "" && p != "." {
			if f, err := fsys.Open(p); err == nil {
				_ = f.Close()
				fileServer.ServeHTTP(w, req)
				return
			}
		}
		// SPA fallback
		r2 := req.Clone(req.Context())
		r2.URL.Path = "/"
		fileServer.ServeHTTP(w, r2)
	})
}
