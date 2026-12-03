# Analytics (DuckDB scaffold)

empty dim/fact schema for future fleet analytics. **No ingestion
pipeline this wave** — tables are created but not populated. Management Postgres
(River, sqlc admin) and fleet ETL remain out of scope.

## Placement

DuckDB requires CGO. The package lives at `app/services/analytics` with build tag
`duckdb`:

| Build | Command | Behavior |
|-------|---------|----------|
| Default (CI) | `go test ./app/services/analytics/...` | Path + DDL docs; `Open` returns `ErrNotBuilt` |
| DuckDB | `CGO_ENABLED=1 go test -tags duckdb ./app/services/analytics/...` | Opens DuckDB, applies scaffold DDL |

Core `go test ./...` stays CGO-free; the `go-duckdb` module is linked only when
`-tags duckdb` is set.

## Default paths

| File | Resolution |
|------|------------|
| Analytics DuckDB | `$KCADDY_ANALYTICS_DB_PATH` or `$XDG_STATE_HOME/kcaddy/analytics.duckdb` |
| caddyops SQLite (ATTACH source) | `$KCADDY_OPS_DB_PATH` or `$XDG_STATE_HOME/kcaddy/caddyops.sqlite` (see `caddyops`) |

## Scaffold tables

- `dim_host` — `host_id`, `hostname`, `first_seen`, `last_seen`, `deleted_at`
- `fact_build_runs` — `host_id`, `build_id`, `config_sha256`, `ok`, `issue_count`, `at`
- `fact_reload_events` — `host_id`, `reload_id`, `ok`, `rebuilt`, `skipped`, `at`

DDL is applied via `CREATE TABLE IF NOT EXISTS` on open (duckdb build only). No GORM
AutoMigrate on production paths.

## ATTACH caddyops SQLite

Per-host ops SQLite from `caddyops` can be attached for future cross-host queries:

```sql
ATTACH '…/caddyops.sqlite' AS host0;
```

Go helper (requires `-tags duckdb`):

```go
store, err := analytics.OpenDefault(ctx)
if err != nil { ... }
defer store.Close()
opsPath, _ := analytics.DefaultCaddyOpsSQLitePath()
_ = store.AttachHostSQLite(ctx, opsPath, "host0")
```

Replace `…/caddyops.sqlite` with the resolved path on each host. Alias must match
`[A-Za-z_][A-Za-z0-9_]*` (e.g. `host0`, `host1`).

## Out of scope (this wave)

- Log shipping / ETL from caddyops into fact tables
- Fleet registration or mgmt UI
- River job workers or mgt Postgres schema changes.

The analytics DB path may be surfaced via `kcaddyctl mgmt` stub only.
