# Installation

kCaddy installs on Linux (amd64 or arm64). The installer is a POSIX `sh` script.

## Requirements

- `curl`, `tar`, `openssl`, `sha256sum`
- glibc 2.35 or newer (older only produces a warning)
- Source mode also needs Go (version from `go.mod`) and `gcc`
- `caddy` on PATH is needed to run redirectors; if missing, the installer only warns

## Install

Pick one way.

```sh
# 1. One-liner
curl -fsSL https://github.com/3a9f6a8896/kCaddy2/raw/main/install.sh | sh -s -- --yes

# 2. From a checkout
sh ./install.sh

# 3. Guided wizard (from a checkout)
task install:wizard
```

Without a terminal and without `--yes`, the installer stops with "re-run with --yes". Prompts read from `/dev/tty`.

### Binary vs source

| Mode | What it does |
|------|--------------|
| `binary` (default) | Downloads the release archive for your CPU and verifies it against `checksums.txt`. A mismatch refuses to install. |
| `source` | Downloads the source plus the prebuilt web UI and compiles locally. Slower; needs Go and gcc. |

### Installer options

| Flag | Meaning |
|------|---------|
| `--yes`, `-y` | Non-interactive, accept defaults |
| `--dir PATH` | Install directory (default `/opt/kcaddy`; absolute, at least two levels deep, characters `A-Za-z0-9._/-`) |
| `--mode binary\|source` | See above |
| `--version V` | Version to install (default latest) |
| `--service` / `--no-service` | Install or skip the systemd unit |
| `--no-symlink` | Do not create `/usr/local/bin/kcaddy` |
| `--host`, `--repo OWNER/NAME` | Download source (defaults `github.com`, `3a9f6a8896/kCaddy2`) |
| `--uninstall` | Remove kCaddy |
| `--help`, `-h` | Help |

Each flag has an environment form: `KCADDY_YES`, `KCADDY_DIR`, `KCADDY_MODE`, `KCADDY_VERSION`, `KCADDY_SERVICE`, `KCADDY_HOST`, `KCADDY_REPO`, `KCADDY_UNINSTALL`. Also: `GITHUB_TOKEN` (private repos), `KCADDY_SYMLINK_DIR` (default `/usr/local/bin`), `KCADDY_UNIT_PATH`, `KCADDY_PRINT_UNIT=1` (print the unit instead of installing), `KCADDY_PORT` (port the installer polls for readiness, default 7770).

## What gets installed

```
/opt/kcaddy/
  bin/       kcaddy (and kcaddy.prev after an upgrade)
  config/    .env (mode 600), kcaddy.yaml   (directory mode 700)
  data/      databases and runtime files    (directory mode 700)
  logs/
```

On first install `config/.env` is created and filled with generated secrets: `KCADDY_CRYPTO_KEY`, `KCADDY_ADMIN_PASSWORD`, `KCADDY_JWT_PRIVATE_KEY`. It also sets `KCADDY_ENV=production` and asks for a PostgreSQL `DATABASE_URL` (leave blank for in-memory, which loses data on restart). Existing values are never overwritten.

> [!warning]
> Back up `KCADDY_CRYPTO_KEY`. Data encrypted at rest cannot be read without it.

## systemd service

If you accept the service, `kcaddy.service` runs `/opt/kcaddy/bin/kcaddy mgt serve` as the installing user with `KCADDY_HOME` set, restarting on failure. With `--yes` and no existing unit, no service is installed unless you pass `--service`.

## Verify

The installer runs `kcaddy version` and waits up to 30 seconds for `http://127.0.0.1:7770/readyz`. On failure it prints the rollback command (`mv kcaddy.prev kcaddy` in `bin/`). Check manually:

```sh
curl -sf http://127.0.0.1:7770/readyz
```

## Upgrade

Re-run the installer (or `task update`). `.env` is preserved and the old binary is kept as `bin/kcaddy.prev`.

## Uninstall

```sh
task uninstall          # or: sh install.sh --uninstall
```

Removes the unit, symlink, and binary. Config, data, and logs are kept unless you confirm; if you do, they are moved to `/opt/kcaddy.removed-<UTC time>` rather than deleted. With `--yes` they are kept unless `KCADDY_ASSUME_DELETE_DATA=1`.

## Task list

Run from a repository checkout. Use the name or the number: `task stop` equals `task 3`.

| ID | Task | What it does |
|----|------|--------------|
| 1 | `install:wizard` | Run the guided installer |
| 2 | `start` | Start kCaddy (systemd if installed, else background process) |
| 3 | `stop` | Stop it (waits up to 10 s after SIGTERM) |
| 4 | `status` | Show state, version, and readiness |
| 5 | `logs` | Follow logs (`journalctl` or `logs/kcaddy.log`) |
| 6 | `update` | Re-run the installer non-interactively into `$KCADDY_HOME` (default `/opt/kcaddy`) |
| 7 | `backup` | Archive config and data to `$KCADDY_HOME/backups/kcaddy-<time>.tar.gz` (mode 600) |
| 8 | `uninstall` | Run the uninstaller |
| 9 | `docker:up` | Build and start with Docker Compose; waits for the Console on port 7770 |
| 10 | `docker:down` | Stop the Docker stack |

`task status` checks readiness on port 7770 by default; set `KCADDY_MGT_PORT` if you changed the server port.

Next: [Configuration](02-configuration.md). Problems: [Troubleshooting](07-troubleshooting.md).
