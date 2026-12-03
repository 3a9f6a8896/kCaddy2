package store_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSignaturesGooseMigrationContract(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("migrations/pg/00016_signatures.sql")
	require.NoError(t, err, "pg-only goose 00016_signatures.sql must exist")
	text := string(raw)

	assert.Contains(t, text, "CREATE TABLE IF NOT EXISTS signatures")
	assert.Contains(t, text, "CREATE TABLE IF NOT EXISTS signature_list_sources")
	assert.Contains(t, text, "CREATE TABLE IF NOT EXISTS signature_list_memberships")
	assert.Contains(t, text, "signatures_kind_value_live")
	assert.Contains(t, text, "(kind, value)")
	assert.Contains(t, text, "WHERE deleted_at IS NULL")
	assert.Regexp(t, regexp.MustCompile(`seen_count\s+BIGINT\s+NOT NULL\s+DEFAULT 1`), text)
	assert.Contains(t, text, "deleted_at")
	assert.Contains(t, text, "CHECK")
	assert.NotRegexp(t, regexp.MustCompile(`(?i)gen_random_uuid\s*\(`), text)

	_, err = os.Stat("migrations/sqlite/00016_signatures.sql")
	assert.True(t, os.IsNotExist(err), "must not add sqlite 00016_signatures.sql")
}

func TestSignatureEventsGooseMigrationContract(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("migrations/pg/00017_signature_events.sql")
	require.NoError(t, err, "pg-only goose 00017_signature_events.sql must exist")
	text := string(raw)

	assert.Contains(t, text, "signatures_origin_check")
	assert.Contains(t, text, "'honeypot'")
	assert.Contains(t, text, "CREATE TABLE IF NOT EXISTS signature_events")
	assert.Contains(t, text, "deleted_at")
	assert.Contains(t, text, "previous_verdict")
	assert.Contains(t, text, "signature_events_sig_occurred")
	assert.Contains(t, text, "-- +goose StatementBegin", "Down DO block must be a single goose statement")
	assert.Contains(t, text, "-- +goose StatementEnd")
	assert.NotContains(t, strings.ToLower(text), "signature_tail_cursors", "S5 owns tailer/cursors")
	assert.NotRegexp(t, regexp.MustCompile(`(?i)gen_random_uuid\s*\(`), text)

	_, err = os.Stat("migrations/sqlite/00017_signature_events.sql")
	assert.True(t, os.IsNotExist(err), "must not add sqlite 00017_signature_events.sql")
}

func TestSignatureTailCursorsGooseMigrationContract(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("migrations/pg/00018_signature_tail_cursors.sql")
	require.NoError(t, err, "pg-only goose 00018_signature_tail_cursors.sql must exist")
	text := string(raw)

	assert.Contains(t, text, "CREATE TABLE IF NOT EXISTS signature_tail_cursors")
	assert.Contains(t, text, "PRIMARY KEY")
	assert.Contains(t, text, "inode")
	assert.Contains(t, text, "byte_offset")
	assert.Contains(t, text, "updated_at")
	assert.Contains(t, text, "DROP TABLE IF EXISTS signature_tail_cursors")
	assert.NotRegexp(t, regexp.MustCompile(`(?i)gen_random_uuid\s*\(`), text)
	create := text
	if i := strings.Index(text, "CREATE TABLE"); i >= 0 {
		create = text[i:]
	}
	assert.NotRegexp(t, regexp.MustCompile(`(?i)\bNOW\s*\(`), create)
	assert.NotRegexp(t, regexp.MustCompile(`(?i)DELETE\s+FROM\s+signature_`), text)

	_, err = os.Stat("migrations/sqlite/00018_signature_tail_cursors.sql")
	assert.True(t, os.IsNotExist(err), "must not add sqlite 00018_signature_tail_cursors.sql")
}

func TestSignaturesSQLCQueriesContract(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("queries/pg/signatures.sql")
	require.NoError(t, err, "queries/pg/signatures.sql must exist")
	text := string(raw)

	assert.Contains(t, text, "-- name: GetSignatureByKindValue :one")
	lookup := queryBody(text, "GetSignatureByKindValue")
	require.NotEmpty(t, lookup, "GetSignatureByKindValue body")
	assert.Contains(t, lookup, "kind = $1")
	assert.Contains(t, lookup, "value = $2")
	assert.NotContains(t, lookup, "deleted_at IS NULL", "kind/value lookup must include tombstones")

	assert.Contains(t, text, "last_seen_at DESC")
	assert.Contains(t, text, "id DESC")
	assert.Contains(t, text, "-- name: GetLiveSignature :one")
	assert.Contains(t, text, "-- name: InsertSignature :one")
	assert.Contains(t, text, "-- name: PatchSignatureLabels :one")
	assert.Contains(t, text, "-- name: SoftDeleteSignature :exec")
	assert.Contains(t, text, "-- name: ListBlockSetCandidates :many")
	assert.Contains(t, text, "-- name: InsertSignatureEvent :one")
	assert.Contains(t, text, "-- name: ListSignatureEvents :many")
	assert.Contains(t, text, "-- name: StampSignatureOrigin :exec")
	assert.Contains(t, text, "-- name: SetSignatureVerdictBad :one")
	assert.Contains(t, text, "-- name: GetSignatureTailCursor :one")
	assert.Contains(t, text, "-- name: ListSignatureTailCursors :many")
	assert.Contains(t, text, "-- name: UpsertSignatureTailCursor :one")
	assert.Contains(t, text, "-- name: SoftDeleteAgedGoodSignatures :execrows")
	assert.Contains(t, text, "-- name: SoftDeleteAgedHoneypotOverflow :execrows")
	assert.Contains(t, text, "-- name: SoftDeleteAgedSignatureEvents :execrows")

	events := queryBody(text, "ListSignatureEvents")
	require.NotEmpty(t, events, "ListSignatureEvents body")
	assert.Contains(t, events, "deleted_at IS NULL")
	assert.Contains(t, events, "occurred_at DESC")
	assert.Contains(t, events, "id DESC")
	assert.NotContains(t, strings.ToUpper(text), "DELETE FROM SIGNATURE_EVENTS")
	assert.NotRegexp(t, regexp.MustCompile(`(?i)DELETE\s+FROM\s+signature_events`), text)
	assert.NotRegexp(t, regexp.MustCompile(`(?i)DELETE\s+FROM\s+signatures\b`), text)
	assert.NotRegexp(t, regexp.MustCompile(`(?i)DELETE\s+FROM\s+signature_tail_cursors`), text)

	aged := queryBody(text, "SoftDeleteAgedGoodSignatures")
	require.NotEmpty(t, aged)
	assert.Contains(t, aged, "deleted_at")
	assert.Contains(t, aged, "verdict = 'good'")
	assert.Contains(t, aged, "origin IN")

	overflow := queryBody(text, "SoftDeleteAgedHoneypotOverflow")
	require.NotEmpty(t, overflow)
	assert.Contains(t, overflow, "origin = 'honeypot'")
	assert.Contains(t, overflow, "deleted_at")
	assert.NotContains(t, strings.ToUpper(overflow), "DELETE FROM")

	agedEvents := queryBody(text, "SoftDeleteAgedSignatureEvents")
	require.NotEmpty(t, agedEvents)
	assert.Contains(t, agedEvents, "deleted_at")
	assert.NotContains(t, strings.ToUpper(agedEvents), "DELETE FROM")

	candidates := queryBody(text, "ListBlockSetCandidates")
	require.NotEmpty(t, candidates)
	assert.Contains(t, candidates, "deleted_at IS NULL")
	assert.Contains(t, strings.ToLower(candidates), "select")
	assert.NotContains(t, strings.ToLower(candidates), "update signatures")

	for _, name := range []string{
		"UpsertSignatureMembership",
		"InsertSignatureListSource",
		"UpdateSignatureListSource",
		"TouchSignatureListSourceRefresh",
		"RestoreSignature",
		"TouchSignatureSeen",
		"InsertSignature",
		"StampSignatureOrigin",
		"UpsertSignatureTailCursor",
	} {
		body := queryBody(text, name)
		require.NotEmpty(t, body, name)
		if name == "InsertSignature" {
			continue
		}
		check := body
		if idx := strings.Index(strings.ToUpper(body), "RETURNING"); idx >= 0 {
			check = body[:idx]
		}
		assert.NotContainsf(t, strings.ToLower(check), "verdict", "%s must not write signatures.verdict", name)
	}
	patch := queryBody(text, "PatchSignatureLabels")
	assert.Contains(t, patch, "verdict", "operator PATCH is the only operator verdict writer")
	setBad := queryBody(text, "SetSignatureVerdictBad")
	require.NotEmpty(t, setBad)
	assert.Contains(t, setBad, "verdict = 'bad'", "tailer honeypot flip is the only automated verdict writer")

	_, err = os.Stat("queries/sqlite/signatures.sql")
	assert.True(t, os.IsNotExist(err), "must not add queries/sqlite/signatures.sql")
}

func queryBody(src, name string) string {
	needle := "-- name: " + name + " "
	start := strings.Index(src, needle)
	if start < 0 {
		return ""
	}
	rest := src[start:]
	next := strings.Index(rest[len(needle):], "-- name:")
	if next < 0 {
		return rest
	}
	return rest[:len(needle)+next]
}
