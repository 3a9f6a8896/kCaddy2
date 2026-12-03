package agents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/google/uuid"
)

// Credential is a management-side agent identity with hashed token only.
type Credential struct {
	ID        string
	Name      string
	TokenHash string
}

// ListCredentials returns non-deleted agent credentials for WS authentication.
func ListCredentials(ctx context.Context, db *store.DB) ([]Credential, error) {
	switch db.Driver() {
	case "postgres":
		return listCredentialsPostgres(ctx, db)
	case "sqlite":
		return listCredentialsSQLite(ctx, db)
	default:
		return nil, fmt.Errorf("agents: unsupported driver %q", db.Driver())
	}
}

func listCredentialsPostgres(ctx context.Context, db *store.DB) ([]Credential, error) {
	rows, err := db.Pool().Query(ctx,
		`SELECT id::text, name, token_hash FROM agents WHERE deleted_at IS NULL`,
	)
	if err != nil {
		return nil, fmt.Errorf("agents: list credentials: %w", err)
	}
	defer rows.Close()

	var out []Credential
	for rows.Next() {
		var c Credential
		if err := rows.Scan(&c.ID, &c.Name, &c.TokenHash); err != nil {
			return nil, fmt.Errorf("agents: scan credential: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func listCredentialsSQLite(ctx context.Context, db *store.DB) ([]Credential, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id, name, token_hash FROM agents WHERE deleted_at IS NULL`,
	)
	if err != nil {
		return nil, fmt.Errorf("agents: list credentials (sqlite): %w", err)
	}
	defer rows.Close()

	var out []Credential
	for rows.Next() {
		var c Credential
		if err := rows.Scan(&c.ID, &c.Name, &c.TokenHash); err != nil {
			return nil, fmt.Errorf("agents: scan credential: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// EnrollBootstrapAgent inserts one agent row for a bootstrap token when absent.
// idempotent on token_hash — returns the existing agent id when already enrolled.
func EnrollBootstrapAgent(ctx context.Context, db *store.DB, pepper, name, rawToken string) (agentID string, err error) {
	if rawToken == "" {
		return "", fmt.Errorf("agents: bootstrap token must not be empty")
	}
	hash := agentproto.HashToken(rawToken, pepper)

	existing, err := findAgentByTokenHash(ctx, db, hash)
	if err != nil {
		return "", err
	}
	if existing != "" {
		return existing, nil
	}

	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("agents: new agent id: %w", err)
	}
	tokenID, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("agents: new token id: %w", err)
	}
	now := time.Now().UTC()

	switch db.Driver() {
	case "postgres":
		_, err = db.Pool().Exec(ctx,
			`INSERT INTO agents (id, name, token_id, token_hash, status, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, 'offline', $5, $5)`,
			id, name, tokenID.String(), hash, now,
		)
	case "sqlite":
		_, err = db.ExecContext(ctx,
			`INSERT INTO agents (id, name, token_id, token_hash, status, created_at, updated_at)
			 VALUES (?, ?, ?, ?, 'offline', ?, ?)`,
			id.String(), name, tokenID.String(), hash, now, now,
		)
	default:
		return "", fmt.Errorf("agents: unsupported driver %q", db.Driver())
	}
	if err != nil {
		return "", fmt.Errorf("agents: enroll bootstrap agent: %w", err)
	}
	return id.String(), nil
}

func findAgentByTokenHash(ctx context.Context, db *store.DB, hash string) (string, error) {
	switch db.Driver() {
	case "postgres":
		var id string
		err := db.Pool().QueryRow(ctx,
			`SELECT id::text FROM agents WHERE token_hash = $1 AND deleted_at IS NULL`,
			hash,
		).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("agents: lookup by token hash: %w", err)
		}
		return id, nil
	case "sqlite":
		var id string
		err := db.QueryRowContext(ctx,
			`SELECT id FROM agents WHERE token_hash = ? AND deleted_at IS NULL`,
			hash,
		).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("agents: lookup by token hash: %w", err)
		}
		return id, nil
	default:
		return "", fmt.Errorf("agents: unsupported driver %q", db.Driver())
	}
}
