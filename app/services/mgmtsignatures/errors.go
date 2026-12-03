package mgmtsignatures

import (
	"errors"
)

const httpRefreshDeferred = "http_refresh_deferred"

var (
	ErrInvalidCursor         = errors.New("mgmtsignatures: invalid cursor")
	ErrConflict              = errors.New("mgmtsignatures: conflict")
	ErrNotFound              = errors.New("mgmtsignatures: not found")
	ErrIngestInProgress      = errors.New("mgmtsignatures: ingest in progress")
	ErrDuckDBRequired        = errors.New("mgmtsignatures: duckdb required")
	ErrDatabaseRequired      = errors.New("mgmtsignatures: database required")
	ErrBadRequest            = errors.New("mgmtsignatures: bad request")
	ErrPathEscape            = errors.New("mgmtsignatures: path escape")
	ErrPayloadTooLarge       = errors.New("mgmtsignatures: payload too large")
	ErrMaterializeInProgress = errors.New("mgmtsignatures: materialize in progress")
	ErrReloadRefused         = errors.New("mgmtsignatures: reload refused")
	ErrDaemonUnreachable     = errors.New("mgmtsignatures: daemon unreachable")
	ErrAssetsWrite           = errors.New("mgmtsignatures: assets write failed")
)
