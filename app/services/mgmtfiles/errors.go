package mgmtfiles

import "errors"

// ErrRootsUnavailable is returned when a root id cannot be resolved or is marked unavailable.
var ErrRootsUnavailable = errors.New("mgmtfiles: roots unavailable")

// ErrForbidden is returned for traversal, symlink access, or other refused paths.
var ErrForbidden = errors.New("mgmtfiles: forbidden")

// ErrNotFound is returned when a path does not exist within the jail.
var ErrNotFound = errors.New("mgmtfiles: not found")

// ErrBadPath is returned when relative path grammar is invalid.
var ErrBadPath = errors.New("mgmtfiles: invalid path")

// ErrPayloadTooLarge is returned when file content exceeds MaxContentBytes.
var ErrPayloadTooLarge = errors.New("mgmtfiles: payload too large")

// ErrConflict is returned when a mutation would overwrite or delete a non-empty resource.
var ErrConflict = errors.New("mgmtfiles: conflict")

// ErrCSRFRequired is returned when X-KCaddy-Mgmt-Action is missing or invalid.
var ErrCSRFRequired = errors.New("mgmtfiles: csrf header required")

// ErrMutationBindDenied is returned when mutations are refused by the bind gate (P16).
var ErrMutationBindDenied = errors.New("mgmtfiles: mutation bind gate denied")

// ErrRateLimited is returned when the mutation token bucket is exhausted (P6).
var ErrRateLimited = errors.New("mgmtfiles: rate limited")

// ErrCrossRoot is returned when a move spans different filesystem roots.
var ErrCrossRoot = errors.New("mgmtfiles: cross-root move")
