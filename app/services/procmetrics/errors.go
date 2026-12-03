package procmetrics

import (
	"errors"
	"fmt"
)

// ErrMetricsUnavailable is returned when /proc metrics cannot be read (missing entry,
// permission denied, non-Linux, hidepid, etc.). Use errors.Is to detect it; unwrap for
// the operator-safe reason via UnavailableError.Reason.
var ErrMetricsUnavailable = errors.New("process metrics unavailable")

// UnavailableError carries an operator-safe reason for metrics failure.
type UnavailableError struct {
	Reason string
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("process metrics unavailable: %s", e.Reason)
}

// Is reports whether target is ErrMetricsUnavailable.
func (e *UnavailableError) Is(target error) bool {
	return target == ErrMetricsUnavailable
}

func newUnavailable(reason string) error {
	return &UnavailableError{Reason: reason}
}
