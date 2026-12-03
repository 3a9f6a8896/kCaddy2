package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/framework"
	"go.uber.org/zap"
)

// publicManifest returns a manifest with active=public edition.
// auth and admin are only in [standard, enterprise], so ModuleEnabled returns false for them.
func publicManifest() *framework.Manifest {
	return &framework.Manifest{
		Editions: framework.EditionsConfig{
			Active:    "public",
			Available: []string{"public", "standard", "enterprise"},
		},
		Modules: map[string]framework.ModuleSpec{
			"serve":       {Scaffold: true, Runtime: true, Editions: []string{"public", "standard", "enterprise"}},
			"healthcheck": {Scaffold: true, Runtime: true, Editions: []string{"public", "standard", "enterprise"}},
			"auth":        {Scaffold: true, Runtime: true, Editions: []string{"standard", "enterprise"}},
			"admin":       {Scaffold: true, Runtime: true, Editions: []string{"standard", "enterprise"}},
			"profile":     {Scaffold: true, Runtime: true, Editions: []string{"standard", "enterprise"}},
			"portal":      {Scaffold: false, Runtime: false, Editions: []string{"standard", "enterprise"}},
		},
	}
}

// TestEditionGate_PublicEdition verifies that auth and admin routes are truly absent
// (not just forbidden) when the active edition is "public" (R13).
func TestEditionGate_PublicEdition(t *testing.T) {
	cfg, err := config.Parse(config.DefaultYAML())
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}

	srv := httpapi.NewWithManifest(cfg, zap.NewNop(), publicManifest())
	h := srv.Handler()

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/auth/login"},
		{http.MethodPost, "/api/v1/auth/logout"},
		{http.MethodGet, "/api/v1/admin/users"},
		{http.MethodGet, "/api/v1/admin/settings/config"},
		{http.MethodGet, "/api/v1/me"},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404 (route absent in public edition)",
				tc.method, tc.path, rec.Code)
		}
	}
}
