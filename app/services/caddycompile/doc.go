// Package caddycompile orchestrates redirector Caddyfile generation.
//
// Build validates via caddyconfig, skips unchanged configs via BuildState
// (.kcaddy_state SHA256), renders generators into a sibling temp directory,
// then atomically publishes Caddyfile + helpers/ + sites-enabled/.
// Template/render errors abort the build — never swallowed.
package caddycompile
