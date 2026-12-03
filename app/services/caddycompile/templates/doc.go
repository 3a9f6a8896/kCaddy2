// Package templates embeds the Caddyfile pongo2 render substrate (ported from
// Python Jinja .j2 files).
//
// Injection posture: YAML string fields are untrusted input into
// Caddyfile text. HTML autoescape is off (irrelevant for Caddyfile). Escaping /
// allowlisting of values that land in directive position is owned by the
// generators — this package only loads and renders templates.
package templates
