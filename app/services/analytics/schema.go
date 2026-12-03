package analytics

// Scaffold DDL for dim/fact tables. Empty tables only — no ingestion.
var scaffoldStatements = []string{
	`CREATE TABLE IF NOT EXISTS dim_host (
		host_id    UUID PRIMARY KEY NOT NULL,
		hostname   VARCHAR,
		first_seen TIMESTAMP,
		last_seen  TIMESTAMP,
		deleted_at TIMESTAMP
	)`,
	`CREATE TABLE IF NOT EXISTS fact_build_runs (
		host_id        UUID NOT NULL,
		build_id       UUID NOT NULL,
		config_sha256  VARCHAR NOT NULL,
		ok             BOOLEAN NOT NULL DEFAULT FALSE,
		issue_count    INTEGER NOT NULL DEFAULT 0,
		at             TIMESTAMP NOT NULL,
		PRIMARY KEY (host_id, build_id)
	)`,
	`CREATE TABLE IF NOT EXISTS fact_reload_events (
		host_id    UUID NOT NULL,
		reload_id  UUID NOT NULL,
		ok         BOOLEAN NOT NULL DEFAULT FALSE,
		rebuilt    BOOLEAN NOT NULL DEFAULT FALSE,
		skipped    BOOLEAN NOT NULL DEFAULT FALSE,
		at         TIMESTAMP NOT NULL,
		PRIMARY KEY (host_id, reload_id)
	)`,
}

// SchemaStatements returns the ordered DDL for the analytics scaffold (tests/docs).
func SchemaStatements() []string {
	out := make([]string, len(scaffoldStatements))
	copy(out, scaffoldStatements)
	return out
}

// AttachHostSQLiteSQL documents ATTACH of a per-host caddyops SQLite file.
// alias must be a simple identifier (e.g. host0). Path is single-quoted for docs;
// production callers should use Store.AttachHostSQLite with validated inputs.
func AttachHostSQLiteSQL(sqlitePath, alias string) string {
	return "ATTACH '" + sqlitePath + "' AS " + alias + ";"
}
