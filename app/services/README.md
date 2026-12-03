# app/services

Transport-agnostic business logic, persistence (sqlc + pgx), and framework infrastructure.

| Subpath | Role |
|---------|------|
| `framework/` | Embedded `manifest.yaml`, capability flags |
| `store/` | sqlc queries, goose migrations, pool |
| `domain/` | Project extensions (`Register(Hooks)`) |
| (core packages) | Auth, users, events, health — add as modules are implemented |

**Rule:** nothing here imports `app/interfaces/*`.
