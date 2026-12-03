package mgmtscenario

import "errors"

var (
	// ErrNotFound is returned when the scenario or component id is not the live projection.
	ErrNotFound = errors.New("mgmtscenario: not found")
	// ErrInvalidSection is returned when the GUI section key is not in the OpenAPI enum.
	ErrInvalidSection = errors.New("mgmtscenario: invalid section")
	// ErrOversize is returned when the C7 payload exceeds 1 MiB after decode.
	ErrOversize = errors.New("mgmtscenario: payload oversize")
)
