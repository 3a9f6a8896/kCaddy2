// Package scaffold generates edition-specific project copies from the repo source tree.
// It imports only stdlib and app/services/framework — no app/interfaces or app/core.
package scaffold

import (
	"path/filepath"
	"strings"
)

// DenyPaths are path prefixes (relative to repo root) that the generator ALWAYS
// refuses to copy into the output, regardless of edition.
// Touched protected paths are marked ActionDeny and never written (fail-closed
// relative to copy). AbsoluteDeny* adds a stronger check: ActionCopy of those
// paths is a hard Plan/Apply error.
var DenyPaths = []string{
	".git",
	"ai-os",
	"project",
	"examples",
	"sandbox",
	// Workspace files reference sibling modules not present in the scaffold output.
	"go.work",
	"go.work.sum",
}

// AbsoluteDenyPrefixes are path prefixes that must never be copied. If any appear
// in a plan as ActionCopy, Plan/Apply returns an error (fail-closed).
// Includes secrets and project meta that DenyPaths already skip via "project".
var AbsoluteDenyPrefixes = []string{
	"secrets",
	"project/memory",
	"project/session",
}

// IsAbsoluteDeny reports whether rel (forward-slash path) is absolutely denied:
// secrets/, project/memory/, project/session/, .env*, or private-key filenames.
func IsAbsoluteDeny(rel string) bool {
	rel = filepath.ToSlash(rel)
	for _, prefix := range AbsoluteDenyPrefixes {
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
			return true
		}
	}
	base := filepath.Base(rel)
	if base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasPrefix(base, ".env_") {
		return true
	}
	switch base {
	case "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", "id_rsa.pub", "id_ed25519.pub":
		return true
	}
	if strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
		return true
	}
	return false
}

// ModuleExclude maps a module name to the set of relative path prefixes that
// belong exclusively to that module. When the module is disabled for the target
// edition, files whose relative path starts with any of these prefixes are
// omitted from the output.
//
// Paths ending in "/" are directory prefixes; others are exact file matches.
// This table is the authoritative, hand-audited source — never generated.
var ModuleExclude = map[string][]string{
	"auth": {
		"app/services/auth/",
		"app/services/apikeys/",
		"app/interfaces/http/actor_middleware.go",
		"app/interfaces/http/auth_context.go",         // references APIHandler
		"app/interfaces/http/auth_error_mapper.go",    // references port.ErrX constants
		"app/interfaces/http/handler_auth_tokens.go",  // references APIHandler + writeAPIError
		"app/interfaces/http/ratelimit_middleware.go", // references writeAPIError
		"app/interfaces/http/weblog_middleware.go",    // calls bearerToken
		"app/port/auth.go",
		"app/port/apikeys.go",
	},
	"admin": {
		"app/services/admin/",
		"app/core/", // wires admin/auth/profile into ports; not needed without them
		"app/interfaces/http/handler_admin_engagement.go",
		"app/interfaces/http/handler_admin_logs.go",
		"app/interfaces/http/handler_admin_settings.go",
		"app/interfaces/http/handler_admin_users.go",
	},
	"profile": {
		"app/services/profile/",
		"app/interfaces/http/handler_profile.go",
	},
	"portal": {
		"app/interfaces/http/portal/",
	},
}

// EditionOverride maps edition name → list of destination relative paths whose
// content comes from the embedded editions/ directory instead of the source copy.
// The embedded file for "app/interfaces/http/server.go" in the "public" edition
// lives at "editions/public/http_server.go.tmpl".
//
// Overrides are applied AFTER the filtered copy and replace any file at the same
// destination (whether it was copied or skipped).
//
// Naming convention for embedded templates:
//
//	editions/<edition>/<flat-name>.go.tmpl  →  <destination>
var EditionOverride = map[string]map[string]string{
	"public": {
		"app/interfaces/http/server.go":       "editions/public/http_server.go.tmpl",
		"app/interfaces/http/api_handler.go":  "editions/public/api_handler.go.tmpl",
		"app/interfaces/http/api_response.go": "editions/public/api_response.go.tmpl",
		"app/interfaces/cli/serve.go":         "editions/public/cli_serve.go.tmpl",
	},
}
