package transport

import (
	"math"
	"math/rand"
	"time"
)

// Backoff computes exponential reconnect delays with jitter so a mgt-side outage
// doesn't cause a thundering herd of agents reconnecting in lockstep.
type Backoff struct {
	Base   time.Duration
	Max    time.Duration
	Jitter float64 // fraction of the computed delay, e.g. 0.2 = ±20%

	randFn func() float64 // injectable for deterministic tests; defaults to rand.Float64
}

// DefaultBackoffBase is the first retry delay.
const DefaultBackoffBase = 500 * time.Millisecond

// DefaultBackoffMax caps the retry delay.
const DefaultBackoffMax = 30 * time.Second

// DefaultBackoffJitter is the default jitter fraction.
const DefaultBackoffJitter = 0.2

// NewBackoff returns a Backoff with the package defaults.
func NewBackoff() *Backoff {
	return &Backoff{
		Base:   DefaultBackoffBase,
		Max:    DefaultBackoffMax,
		Jitter: DefaultBackoffJitter,
	}
}

func (b *Backoff) rand() float64 {
	if b.randFn != nil {
		return b.randFn()
	}
	return rand.Float64() //nolint:gosec // reconnect jitter, not security-sensitive
}

// Delay returns the backoff duration for the given 0-indexed attempt number,
// exponential (Base * 2^attempt) capped at Max, with ±Jitter randomization.
// Never returns a negative duration.
func (b *Backoff) Delay(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	base := b.Base
	if base <= 0 {
		base = DefaultBackoffBase
	}
	max := b.Max
	if max <= 0 {
		max = DefaultBackoffMax
	}

	raw := float64(base) * math.Pow(2, float64(attempt))
	if raw > float64(max) || raw <= 0 {
		raw = float64(max)
	}

	jitterFrac := b.Jitter
	if jitterFrac < 0 {
		jitterFrac = 0
	}
	jitterRange := raw * jitterFrac
	delta := jitterRange * (2*b.rand() - 1) // in [-jitterRange, +jitterRange]

	result := raw + delta
	if result < 0 {
		result = 0
	}
	if result > float64(max)*(1+jitterFrac) {
		result = float64(max) * (1 + jitterFrac)
	}
	return time.Duration(result)
}
