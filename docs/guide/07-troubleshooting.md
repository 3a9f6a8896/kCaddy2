# Troubleshooting

Find the message or symptom, then apply the fix. Most likely first.

## Install and start

| Symptom | Fix |
|---------|-----|
| Installer says `re-run with --yes` | No terminal was available. Add `--yes` (or `-y`, or `KCADDY_YES=1`) |
| `--dir` rejected | Use an absolute path, at least two levels deep, only `A-Za-z0-9._/-`, no `..` |
| Checksum mismatch, install refused | The download is corrupt or tampered. Retry; do not bypass |
| `/readyz` never becomes ready after install | Check `task logs`. Run `kcaddy version`. Roll back with `mv bin/kcaddy.prev bin/kcaddy` inside the install dir. If you changed `server.port`, set `KCADDY_PORT` for the installer check |
| `task status` says not ready on a custom port | Set `KCADDY_MGT_PORT` to your `server.port` |
| glibc warning | Your system is older than 2.35; use source mode |
| Port already in use | Change `server.port` ([Configuration](02-configuration.md)) |

## Config file errors

| Message | Fix |
|---------|-----|
| `unknown config key "x"` | Typo or a redirector key in the management config. See [the two files](02-configuration.md) |
| `config file not found: "..."` | Fix the `--config` path or `KCADDY_CONFIG` |
| `read config` / `parse config` / `validate config` / `invalid configuration: ...` | Read the detail after the colon; usually YAML syntax or a bad value |
| `auth_mode is required (solo or team)` / `auth_mode must be "solo" or "team"` | Set `auth_mode` |
| `server.ssl_mode must be none (SSL certificate management not yet supported)` | Remove `ssl_mode` or set `none` |
| `server.port must be between 1 and 65535` | Fix the port |
| `server.host must be a valid IP or hostname` | Fix `server.host` |
| `observability.metrics.path is required when metrics are enabled` | Set a path starting with `/` or disable metrics |
| `portal.bind ... is not a loopback address; set portal.allow_public_bind: true` | Bind to loopback or set the flag |
| `dev_console.bind ... must not reuse server.port` | Use a different port |
| `KCADDY_HOME must be an absolute path` / `is not an existing directory` | Correct `KCADDY_HOME` |
| `store: kcaddy-mgt requires a postgres:// or postgresql:// DSN` | Fix `DATABASE_URL` |

## Secrets and `.env`

| Message | Fix |
|---------|-----|
| `refusing to load ...: not owned by current user` / `group/other-writable (chmod 600)` / `in production: group/other access (chmod 600)` | `chmod 600 config/.env` and make sure you own it |
| `malformed line (want KEY=VALUE)` | Fix the offending line in `.env` |
| `crypto: KCADDY_CRYPTO_KEY must be set in production` | Set a 32+ character key |
| `KCADDY_AGENT_TOKEN_PEPPER must be set in production` | Set it in `.env` |
| `token: JWT signing key required` | Set `KCADDY_JWT_PRIVATE_KEY` (PEM) |
| `refusing to seed in production (use --force to override)` | Add `--force` only if you really mean it |
| `DATABASE_URL is required for db seed` | Set `DATABASE_URL` |
| Lost `KCADDY_CRYPTO_KEY` | Restore from your backup; encrypted data cannot be recovered without it |

## Network and permissions

| Message | Fix |
|---------|-----|
| `refusing non-loopback listen ... with authless mgmt routes` | Set `server.host: 127.0.0.1`, or `KCADDY_MGMT_ALLOW_NON_LOOPBACK=1` on a trusted network |
| `refusing FS mutations on non-loopback listen` / `FS mutations require loopback listen` | Use loopback, or `KCADDY_MGMT_ALLOW_FS_MUTATIONS=1` |
| `live /mgmt/logs requires loopback server.host or server.allow_public_mgmt_logs: true` | Use loopback or set the option |
| `... requires loopback server.host or server.allow_public_mgmt_control: true` (signatures, config write/control, engagements) | Use loopback or set the option |

## CLI and agent

| Message | Fix |
|---------|-----|
| `XDG_RUNTIME_DIR is not set; ... (use --server)` | Set `XDG_RUNTIME_DIR` to a private directory, or pass `--server URL` |
| `kcaddy-agent not reachable on UDS` | Start the agent (`kcaddy agent run`) |
| `socket dir ... is not private` | Use a private, non-world-writable directory, not `/tmp` |
| `--api-key is required` / `--server is required for auth login` / `login failed (N)` | Supply both flags; check the key |
| `--config is required` (caddy run) | Pass `--config PATH` |
| `config invalid (N issues)` | Run `kcaddy validate` |
| `look up caddy binary` | Install Caddy or pass `--caddy-bin` |

## Redirector config issues

Run `kcaddy validate -c config/kcaddy.yaml`. A failure prints `configuration validation failed:` followed by issues:

| Issue | Fix |
|-------|-----|
| `root.unknown_key` | Remove or correct the top-level key |
| `paths.root must be an absolute path` | Use an absolute path |
| `paths.X must be a single path segment` | No `/` or `..` |
| `headers must be 'Name: value'` | Reformat |
| `type must be 'blacklist' or 'whitelist'` / `kind must be 'ip' or 'ua'` | Fix the filter |
| `must define non-empty 'list' and/or 'list_file'` | Add entries |
| `domains is required` / `sitename must be a non-empty string` | Complete the site |
| `tls must be 'internal' or false` | Fix `tls` |
| `coraza` rejects `enabled`, `off`, `engine`, `SecRuleEngine` | Remove those keys |
| `honeypot mode must be block or observe` | Fix `mode` |
| `honeypot trigger_path must start with '/'` | Fix the path (not `/` alone) |
| `ip_source: client_ip requires Caddyfile.trusted_proxies` | Add `trusted_proxies` |
| `unknown sitename` | The referenced site does not exist |
| `catch-all prefixes 0.0.0.0/0 and ::/0 are not allowed` | Use specific ranges |
| `ja4_upstream_header header name is reserved` | Choose another header name |

Back to the [index](README.md).
