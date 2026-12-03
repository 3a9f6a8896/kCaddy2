# app/interfaces/cli

Cobra root and subcommands. Always `RunE`, never `os.Exit` in command handlers. Wired from `cmd/kcaddy/main.go` via `cli.Execute()`.

## Implemented

- `serve` — load config, start HTTP server
- `healthcheck` — probe `/healthz`
- `version` — print version

Global flag: `--config`.

Subcommands gated by embedded framework manifest (`cli.modules.*`).

## Deferred

`build`, `client`, `migrate`, `completion`.

See `docs/technical/modules/cli/README.md` for full command and config resolution docs.
