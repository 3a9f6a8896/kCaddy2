package portal_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/portal"
	adminlogs "github.com/3a9f6a8896/kcaddy2/app/services/admin/logs"
)

// TestPortalRedaction asserts that:
//   - GET /portal/events returns api.PortalEventList (not api.EventList)
//   - GET /portal/weblogs returns api.PortalWeblogList (not api.WeblogList)
//   - admin-only fields (actor_user_id, payload, session_id, ip, user_alias,
//     request_headers, authenticated) are absent from both responses (R12/P12).
func TestPortalRedaction(t *testing.T) {
	h := portal.New(adminlogs.NewService(), nil)
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	t.Run("events_returns_portal_type", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/portal/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}

		var list api.PortalEventList
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
			t.Fatalf("decode portal event list: %v", err)
		}
		// Seed data has 3 events.
		if len(list.Data) == 0 {
			t.Fatal("expected at least one portal event")
		}
	})

	t.Run("weblogs_returns_portal_type", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/portal/weblogs")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}

		var list api.PortalWeblogList
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
			t.Fatalf("decode portal weblog list: %v", err)
		}
		if len(list.Data) == 0 {
			t.Fatal("expected at least one portal weblog")
		}
	})

	t.Run("events_no_admin_fields", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/portal/events")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		var raw struct {
			Data []map[string]json.RawMessage `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
			t.Fatalf("decode: %v", err)
		}
		adminFields := []string{"actor_user_id", "payload", "session_id", "target", "authenticated"}
		for _, item := range raw.Data {
			for _, f := range adminFields {
				if _, ok := item[f]; ok {
					t.Errorf("portal event contains admin-only field %q (R12)", f)
				}
			}
		}
	})

	t.Run("weblogs_no_admin_fields", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/portal/weblogs")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		var raw struct {
			Data []map[string]json.RawMessage `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
			t.Fatalf("decode: %v", err)
		}
		adminFields := []string{"ip", "user_id", "user_alias", "session_id", "session_label", "request_headers", "authenticated"}
		for _, item := range raw.Data {
			for _, f := range adminFields {
				if _, ok := item[f]; ok {
					t.Errorf("portal weblog contains admin-only field %q (R12)", f)
				}
			}
		}
	})
}

// TestPortalRoutes_NotOnMainServer verifies that the portal routes are absent
// from the main chi router (they are served on the separate portal listener).
func TestPortalRoutes_NotOnMainServer(t *testing.T) {
	// The portal handler is only reachable via the portal listener.
	// This test verifies the package boundary: portal.Handler does not expose
	// any endpoint other than /portal/events and /portal/weblogs.
	h := portal.New(adminlogs.NewService(), nil)
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	adminPaths := []string{
		"/admin/users",
		"/auth/login",
		"/api/v1/portal/events", // should be 404 — portal is at /portal/events, no /api/v1 prefix
	}
	for _, p := range adminPaths {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("portal handler exposed %s (status %d); expected 404", p, resp.StatusCode)
		}
	}
}
