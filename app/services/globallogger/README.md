# Global Logger (DuckDB over JSONL + kcaddyd jobs)

query Coraza audit (+ optional `.waf.jsonl` hit) NDJSON under
`{log_dir}/global-logger/` via DuckDB. Management Postgres is never used.

`kcaddyd` runs `RunDaemonJobs` — CRS hit deriver (when
`coraza.crs_enabled`) + `retain_days` sweeper (start + ~hourly).

## Build tag

DuckDB requires CGO. Mirror analytics:

| Build | Command | Behavior |
|-------|---------|----------|
| Default (CI) | `go test ./app/services/globallogger/...` | `List`/`Get`/`Count` return `ErrNotBuilt`; deriver/sweeper always tested |
| DuckDB | `CGO_ENABLED=1 go test -tags duckdb ./app/services/globallogger/...` | Live `read_ndjson_objects` + filters + count-only `Count` |

Console/mgt binaries that serve live `/api/v1/mgmt/logs` should build with `-tags duckdb`.

Task helper: `task test:globallogger:duckdb`.

## Paths

| Concern | Resolution |
|---------|------------|
| JSONL dir | `$KCADDY_GLOBAL_LOGGER_DIR` or `{paths.root}/{paths.log\|logs}/global-logger` from redirector YAML (`$KCADDY_REDIRECTOR_CONFIG` / `config/kcaddy.yaml`) |
| Optional DuckDB cache | `$KCADDY_GLOBALLOGGER_DB_PATH` or `$XDG_STATE_HOME/kcaddy/globallogger.duckdb` |
| Deriver cursors | `$KCADDY_GLOBAL_LOGGER_CURSOR_DIR` or `$XDG_STATE_HOME/kcaddy/global-logger-cursors/{sitename}.offset` |

## Filters

`site`, `group` (site index join), `from`/`to`, `q` (path/UA), `stream=audit|waf|all` (default audit),
`limit` default 100 (max 500), `offset` / `cursor`.

## Bind policy (HTTP)

Live bodies require loopback `server.host` or `server.allow_public_mgmt_logs: true`.
Detail redacts `Authorization` / `Cookie` / `Set-Cookie`.
