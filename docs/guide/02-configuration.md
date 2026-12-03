# Configuration

kCaddy uses two different files that are both commonly named `kcaddy.yaml`. Do not mix them up.

| File | Controls | Used by |
|------|----------|---------|
| Management server config | The kCaddy server itself: port, auth, database, logging | `kcaddy mgt --config` |
| Redirector config | Your Caddy sites, filters, WAF, honeypot | `kcaddy validate`, `kcaddy build`, `kcaddy caddy run --config`, Console [Configuration editor](05-ui/05-configuration.md) |

See [Concepts](06-concepts.md) for how they relate.

## Management server config

Lookup order (first found wins): `--config`, `$KCADDY_CONFIG`, `<KCADDY_HOME>/config/kcaddy.yaml`, `./kcaddy.yaml`, `./config/kcaddy.yaml`. If none exists, a default is generated at `config/kcaddy.yaml`. Unknown keys are rejected (`unknown config key "x"`).

```yaml
auth_mode: team          # required: solo or team
server:
  host: 127.0.0.1
  port: 7770
log:
  level: info
database:
  url: postgres://user:pass@db.example.internal:5432/kcaddy
```

### Access and mode

| Key | Default | Notes |
|-----|---------|-------|
| `auth_mode` | `team` | `solo` or `team`. Solo: one operator, forced password change on a generated admin password, bootstrap file `admin-bootstrap.txt` next to the config, no WebAuthn/TOTP |

### Server

| Key | Default | Notes |
|-----|---------|-------|
| `server.host` | `127.0.0.1` | Env `KCADDY_SERVER_HOST` overrides |
| `server.port` | `7770` | 1-65535 |
| `server.transport` | `http` | `http` or `https` |
| `server.ssl_mode` | `none` | Only `none` is supported |
| `server.global_rps` | `500` | Global request rate limit, 0 or more |
| `server.allow_public_mgmt_logs` | `false` | Allow live log access on a non-loopback host |
| `server.allow_public_mgmt_control` | `false` | Allow config writes, daemon control, signature and engagement changes on a non-loopback host |

### Security

| Key | Default |
|-----|---------|
| `security.lockout_threshold` | 5 |
| `security.rate_limit_rps` | 100 |
| `security.password_policy.min_length` | 12 |
| `security.password_policy.min_character_classes` | 3 (0-4) |
| `security.password_policy.min_strength_score` | 3 (0-4) |

### Logging, metrics, database

| Key | Default | Notes |
|-----|---------|-------|
| `log.level` | `info` | `debug`, `info`, `warn`, `error` |
| `observability.metrics.enabled` | `true` | |
| `observability.metrics.path` | `/metrics` | Must start with `/` |
| `database.url` | none | Env `DATABASE_URL` overrides. Must be `postgres://` or `postgresql://`. Empty means in-memory (deprecated, data lost on restart) |
| `database.max_conns` | 10 | |
| `database.migrate_on_start` | `true` | |

### Optional listeners

| Key | Default | Notes |
|-----|---------|-------|
| `portal.bind` | `127.0.0.1:9080` | Only if the portal module is enabled |
| `portal.allow_public_bind` | `false` | Required for a non-loopback portal bind |
| `dev_console.bind` | empty (off) | Env `KCADDY_DEV_CONSOLE_BIND`; must not reuse `server.port` |

## Environment variables

Variables can be set in the process environment or in `<KCADDY_HOME>/config/.env`. The process environment wins. Only `KCADDY_*` and `DATABASE_URL` keys are accepted in `.env`, and the file must be owned by you and not group/other-writable (`chmod 600`).

### Where things live

| Variable | Meaning |
|----------|---------|
| `KCADDY_HOME` | Install root (absolute, existing). Detected automatically when the binary is in `<home>/bin` with a sibling `config/` |
| `KCADDY_CONFIG` | Path to the management config |
| `KCADDY_ROOT` | Runtime file root (default `<home>/data`) |
| `KCADDY_REDIRECTOR_CONFIG` | Redirector config the Console edits (default `config/kcaddy.yaml`) |
| `KCADDY_AGENT_DB_PATH` | default `<home>/data/agent.db` |
| `KCADDY_OPS_DB_PATH`, `KCADDY_ANALYTICS_DB_PATH`, `KCADDY_GLOBALLOGGER_DB_PATH` | Local database files |
| `KCADDY_GLOBAL_LOGGER_DIR` | Directory of `*.jsonl` Global Logger files |
| `KCADDY_GLOBAL_LOGGER_CURSOR_DIR` | Where read positions are stored |

### Secrets and production

| Variable | Meaning |
|----------|---------|
| `KCADDY_ENV=production` | Strict mode: `.env` must be mode 600; `kcaddy mgt db seed` refuses without `--force`; JWT key, crypto key, and agent token pepper are required |
| `DATABASE_URL` | PostgreSQL connection string |
| `KCADDY_JWT_PRIVATE_KEY` | RSA private key (PEM). Without it an ephemeral key is used (sessions end on restart) |
| `KCADDY_CRYPTO_KEY` | 32+ characters, encrypts data at rest |
| `KCADDY_AGENT_TOKEN_PEPPER` | Required in production |
| `KCADDY_AGENT_BOOTSTRAP_TOKEN` | First-time agent enrollment |
| `KCADDY_ADMIN_PASSWORD` | Initial admin password |
| `KCADDY_ADMIN_RESET` | `1`, `true`, or `yes` resets the admin password |
| `KCADDY_WEBAUTHN_RP_ID` | default `localhost` |
| `KCADDY_WEBAUTHN_ORIGINS` | Comma-separated origins |

### Network safety overrides

| Variable | Meaning |
|----------|---------|
| `KCADDY_MGMT_ALLOW_NON_LOOPBACK=1` | Allow listening on a non-loopback address with unauthenticated management routes |
| `KCADDY_MGMT_ALLOW_FS_MUTATIONS=1` | Allow File Explorer changes on a non-loopback listener |

> [!warning]
> Only set these on a network you control. Prefer keeping `server.host: 127.0.0.1` and fronting it with a proxy.

### Agent and local sockets

| Variable | Meaning |
|----------|---------|
| `KCADDY_MGT_URL` + `KCADDY_AGENT_TOKEN` | Both required for an agent to phone home; `KCADDY_AGENT_ID` optional |
| `XDG_RUNTIME_DIR` | Required for local sockets (`kcaddy/agent.sock`, `caddyd.sock`); must be private, not `/tmp` |
| `XDG_STATE_HOME` | State location |
| `CI` | Disables the progress spinner |

> [!note]
> Port variable names: the server port comes from `server.port`. `KCADDY_PORT` is only used by the installer's readiness check, and `KCADDY_MGT_PORT` only by `task status`. Set them to match `server.port` if you changed it.

## Redirector config

This describes your Caddy sites. Check it with `kcaddy validate` and publish with `kcaddy build` ([CLI](03-cli.md)). Unknown top-level keys are errors.

Top-level keys: `paths`, `force_rebuild`, `helpers`, `coraza`, `fingerprints`, `honeypot`, `Caddyfile`, `sites`.

```yaml
paths:
  root: /opt/kcaddy/data/redirector     # must be absolute
honeypot:
  mode: observe
  trigger_path: /honeypot
sites:
  - sitename: landing
    domains: [landing.example.com]
    reverse_proxy_template: default
    tls: internal
```

| Section | Key points |
|---------|-----------|
| `paths` | `root` absolute; `config_dir`, `www`, `log`, `storage`, `assets` are single path segments (no `/` or `..`) |
| `coraza` (WAF) | Defaults: `crs_enabled: false`, `request_body_access: false`, `audit_log_parts: ABCFHZ`, rotation `max_size_mb: 100`, `keep: 7`, `retain_days: 14`, `dir_mode: 0750`. Keys `enabled`, `off`, `engine`, `secruleengine` are rejected |
| `fingerprints` | `ja4h: false` by default |
| `honeypot` | `mode` `observe` (log) or `block`; `trigger_path` default `/honeypot` (starts with `/`, not just `/`); `sites` none, `all`, or a list; `ip_source` `remote_ip` (default) or `client_ip`; `ua_header` default `User-Agent`; `retain_days` 30. `client_ip` needs `Caddyfile.trusted_proxies`; `remote_ip` cannot be combined with it |
| `Caddyfile` | Global Caddy settings: `auto_https`, `encode`, `tls`, `log`, `default_page`, `error`, `handle`, `trusted_proxies` (`ranges` required, `strict` default true) and template/import options |
| `sites[]` | Required `domains` and `sitename`. Optional `group`, `enable`, `tls` (`internal` or `false`), `root`, `handle`, `headers_template`, `filters_templates`, `matchers_templates`, `reverse_proxy_template`, `ja4_upstream_header`, `honeypot.ua_header`, and others |
| filters | `type` `blacklist` or `whitelist`; `kind` `ip` or `ua`; `list` and/or `list_file`; `source` `remote_ip` or `client_ip` (ip kind only) |

`kcaddy schema export` prints the full JSON Schema.

Next: [CLI](03-cli.md).
