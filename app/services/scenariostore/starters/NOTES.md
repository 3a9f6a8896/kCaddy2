# Starter provenance (S14)

Every file in this directory is a built-in starter served by
`GET /api/v1/mgmt/config/starters`. Each one validates with **zero errors**
under `caddyconfig.Lint(content, LintOptions{DocChecks: DocChecksError})` with an
empty `JailBase`, and **none contains a `paths` key** (a starter must be
creatable in every engagement, whose jail base differs — see
`caddyconfig/jail.go`).

## Required starters

- **`minimal.yaml`** — the smallest document that lints clean (`force_rebuild:
  false`). A blank canvas.
- **`example.yaml`** — derived from the redirector sample documented in
  `config/kcaddy.yaml.example` (lines 27-33): `fingerprints.ja4h: true` plus one
  site that forwards the CDN JA4 fingerprint header. That sample omits the
  required `sites[].domains`; the host it names (`app.example.com`, the sample's
  own sitename) is reused as the domain rather than inventing a new one.

## Design built-ins

The console design ships three built-in scenarios in an invented flat schema
(gitignored DATA: `sandbox/kcaddy-design-export/.../kCaddy Console.dc.html`,
lines 1392-1444). All three are **included**, re-expressed on the real schema —
every field mapped unambiguously, so nothing was left out.

| id | design scenario | status |
|----|-----------------|--------|
| `evilginx-google.yaml` | Evilginx · Google Workspace | included |
| `evilginx-o365.yaml` | Evilginx · Microsoft 365 | included |
| `evilginx-okta.yaml` | Evilginx · Okta | included |

Mapping applied (per the S14 guide), identical for all three:

- `reverse_proxy.<n>.{uri, transport_mode, tls_insecure_skip_verify,
  tls_server_name}` → `helpers.reverse_proxy.<n>.{uri, transport.mode,
  transport.tls_insecure_skip_verify, transport.tls_server_name}`.
- `reverse_proxy.<n>.{header_up_set, header_up_strip, header_down_set}` →
  `helpers.reverse_proxy.<n>.{header_up.set, header_up.strip, header_down.set}`.
- `response_headers.<n>.{set, strip, defer}` → `helpers.headers.<n>`.
- `filters.<n>` → `helpers.filters.<n>`, with design `mode` → schema `type`
  (`kind`/`list` unchanged).
- `matchers.<n>.clauses[{type, value}]` → `helpers.matchers.<n>` as a bare clause
  list: `type: path` → `{path: <value>}`; `type: header` → `{header: {<name>:
  "<value>"}}` by splitting the design's `"Name: value"` on the first `: `.
- `site.<n>` → a `sites[]` entry with `sitename: <n>`; `tls`, `group`, `enable`,
  `domains`, the four `*_template(s)` refs and `log_auto` → `log.auto` map
  directly; `handle[]` maps per entry.

Fields dropped during re-expression (design-only or empty — never a guess):

- The design's `action` key on a `handle` entry has no schema key: it is implied
  by which sub-block is present (`reverse_proxy_template` for `proxy`, `respond`
  for `respond`).
- Empty design values are omitted rather than materialised: `handle_response_status: ''`
  (no `handle_response`), `filters.source: []` (schema rejects `source` on a
  `kind: ua` filter), `site.root_path: ''` / `file_server: false` (no `root`
  block), and empty `respond_*` / `reverse_proxy_template` / `headers_template` /
  `matchers_templates` on individual handles.

All upstream hosts (`accounts.google.com`, `login.microsoftonline.com`,
`acme.okta.com`), lure domains (`accounts.google-verify-secure.io`,
`login-microsftonline.secure-portal.io`, `acme-okta-verify.secure-sso.io`) and
header values are copied verbatim from the design built-in. Nothing was invented;
nothing was left out.
