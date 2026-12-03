# CLI Reference

The `kcaddy` command runs the server, controls Caddy, and checks configuration.

```sh
kcaddy --help
kcaddy <command> --help
```

## Global flags

| Flag | Meaning |
|------|---------|
| `--no-color` | Disable color |
| `--force-color` | Force color |
| `--plain` | Plain output |
| `--server URL` | Talk to this server instead of the local socket |

## Exit codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | Validation failure |
| 2 | Usage error, read/IO error, or command not implemented |

## Commands

### Server: `kcaddy mgt`

| Command | Purpose |
|---------|---------|
| `kcaddy mgt [--config PATH] serve` | Run the management server and Console. Serves `/livez`, `/readyz`, `/healthz`, `/metrics`. Runs database migrations at start when a database is set |
| `kcaddy mgt db seed [--only users,engagements,logs,settings] [--force]` | Load sample data. Needs `DATABASE_URL`; refuses in production without `--force` |
| `kcaddy mgt new --out DIR [--edition public\|standard\|enterprise] [--standalone] [--module PATH] [--apply]` | Scaffold a new project. Dry run unless `--apply` |
| `kcaddy mgt healthcheck` | Request `/healthz` (5 s timeout) |

### Caddy control: `kcaddy caddy`

| Command | Purpose |
|---------|---------|
| `status` | Show Caddy state |
| `start` | Start Caddy |
| `reload [--force]` | Reload configuration |
| `restart [--grace-ms N]` | Restart |
| `stop [--grace-ms N]` | Stop |
| `processes` | List managed processes |
| `run --config PATH [--caddy-bin PATH] [--peer-cred=true]` | Run Caddy from a redirector config. `--config` is required; `--caddy-bin` defaults to `caddy` on PATH |

### Agent: `kcaddy agent run [--peer-cred=true]`

Runs the local agent on a private socket and connects to the management server if `KCADDY_MGT_URL` and `KCADDY_AGENT_TOKEN` are set ([Configuration](02-configuration.md)).

### Login: `kcaddy auth`

```sh
kcaddy --server https://kcaddy.example.internal auth login --api-key KEY
kcaddy auth status
kcaddy auth logout
```

Credentials are stored in `~/.kcaddy/credentials.json` (mode 600). `--api-key` and `--server` are required for login.

### Configuration checks

| Command | Purpose |
|---------|---------|
| `kcaddy validate [-c config/kcaddy.yaml] [--format text\|json]` | Check the redirector config. Exit 0 valid, 1 invalid, 2 unreadable |
| `kcaddy build [-c config/kcaddy.yaml] [--format text\|json] [--force]` | Validate and publish the Caddyfile tree. Skips when unchanged: "configuration is valid; build skipped (unchanged)". Success: "configuration is valid; Caddyfile tree published" |
| `kcaddy schema export` | Print the JSON Schema of the redirector config |

### Starters

| Command | Purpose |
|---------|---------|
| `kcaddy starter list [--json]` | List built-in guided starters (id, name, description). `--json` emits the full manifest shape shipped in the release archive |
| `kcaddy starter apply <id> --var key=value ... [--var-file <path>] [--domain-from-file <path>] [-o <path>] [--force]` | Render a starter non-interactively and write the resulting `kcaddy.yaml`. Shares the same render path as the Console Guided flow |

Flag rules: `--var` is repeatable only for list-typed fields (e.g. `--var domains=a.com --var domains=b.com`); other keys reject duplicates. `--domain-from-file` reads a newline-separated list (cap 10,000 lines / 1 MiB, strips BOM + CR, dedupes). `-o -` writes to stdout; a path target refuses symlinks and refuses overwrite without `--force`.

### Other

| Command | Purpose |
|---------|---------|
| `kcaddy status` | Show server status |
| `kcaddy version` | Print the version |
| `kcaddy completion bash\|zsh\|fish\|powershell` | Shell completion script |
| `kcaddy mgmt` | Not implemented (exits 2); its fleet and wizard subcommands are placeholders |

## Examples

```sh
# Run the server with an explicit config
kcaddy mgt --config /opt/kcaddy/config/kcaddy.yaml serve

# Validate before building, machine-readable
kcaddy validate -c config/kcaddy.yaml --format json && kcaddy build

# Enable zsh completion
kcaddy completion zsh > "${fpath[1]}/_kcaddy"
```

Related: [Configuration](02-configuration.md), [Troubleshooting](07-troubleshooting.md).
