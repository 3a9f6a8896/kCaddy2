# app/interfaces/http

Chi router, probe endpoints, and Prometheus metrics for the skeleton server.

## Endpoints

- `/livez`, `/healthz` — liveness (`{"status":"ok"}`)
- `/readyz` — readiness (`{"status":"ready"}`; always OK until DB wired)
- `/metrics` — Prometheus (configurable path; default `/metrics`)

Auth middleware not mounted in skeleton. Metrics never behind auth (project policy).

Package name: `httpapi`. Started by `kcaddy serve`.

See `docs/technical/modules/backend/README.md` for architecture context.
