# Concepts

## The pieces

```mermaid
flowchart LR
  Op[Operator] --> Console[Console + API :7770]
  Op --> CLI[kcaddy CLI]
  Console --> Cfg[Redirector kcaddy.yaml]
  CLI --> Cfg
  Cfg -->|build| Tree[Caddyfile tree]
  Tree --> Caddy[Caddy redirector]
  Caddy --> Logs[Global Logger files]
  Logs --> Console
```

- **Management server** (`kcaddy mgt serve`): the Console and API, by default at `http://127.0.0.1:7770`. Configured by the management config.
- **Console**: the web interface. See [Dashboard](05-ui/01-dashboard.md) and the other Console pages linked from the [index](README.md).
- **Redirector config**: a separate YAML describing your Caddy sites. `kcaddy validate` checks it; `kcaddy build` turns it into a Caddyfile tree for Caddy. See [Configuration](02-configuration.md).
- **Agent**: a local helper that controls Caddy on a host, and can report to a management server.
- **Caddy**: the web server that actually serves your sites. kCaddy starts, reloads, and stops it (`kcaddy caddy ...`).

## Terms

| Term | Meaning |
|------|---------|
| Site | One entry in `sites[]`: domains plus how requests are handled |
| Filter | An IP or User-Agent allow/deny list applied to a site |
| Coraza | The web application firewall that can log requests ([Signatures](05-ui/04-signatures.md)) |
| Honeypot | A trap path; hits are logged (`observe`) or blocked (`block`) |
| Fingerprints | JA4 and JA4H client fingerprints recorded for requests |
| Global Logger | Shared request log written as `*.jsonl` and shown in the Console ([Global Logger](05-ui/03-global-logger.md)) |
| Engagement | A tracked operation grouping ([Engagements](05-ui/02-engagements.md)) |

## Auth modes

- `team` (default): multiple users.
- `solo`: one operator; a generated admin password must be changed on first login and is written to `admin-bootstrap.txt` next to the config.

## Loopback by default

The server listens on `127.0.0.1`. Actions that change things (writing config, controlling Caddy, editing signatures, file changes) and live log access are refused on any other address unless you explicitly allow them with `server.allow_public_mgmt_control`, `server.allow_public_mgmt_logs`, or the `KCADDY_MGMT_ALLOW_*` variables. See [Configuration](02-configuration.md).

## Data handling

Nothing is hard-deleted by the application; removal is soft. The uninstaller likewise moves data aside rather than deleting it ([Installation](01-installation.md)).
