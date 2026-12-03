package transport_test

import (
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/agentcli/transport"
	"github.com/stretchr/testify/assert"
)

func TestBackoffGrowsExponentiallyUpToMax(t *testing.T) {
	t.Parallel()

	b := &transport.Backoff{Base: 100 * time.Millisecond, Max: 2 * time.Second, Jitter: 0}
	prev := time.Duration(0)
	for attempt := 0; attempt < 10; attempt++ {
		d := b.Delay(attempt)
		assert.GreaterOrEqual(t, d, prev, "delay should not shrink as attempts increase (no jitter)")
		assert.LessOrEqual(t, d, b.Max, "delay must never exceed Max")
		prev = d
	}
	assert.Equal(t, b.Max, b.Delay(9), "delay should saturate at Max for large attempt counts")
}

func TestBackoffNeverNegative(t *testing.T) {
	t.Parallel()

	b := &transport.Backoff{Base: 10 * time.Millisecond, Max: 50 * time.Millisecond, Jitter: 0.5}
	for attempt := -1; attempt < 20; attempt++ {
		d := b.Delay(attempt)
		assert.GreaterOrEqual(t, d, time.Duration(0))
	}
}

func TestBackoffJitterVaries(t *testing.T) {
	t.Parallel()

	b := transport.NewBackoff()
	b.Jitter = 0.5

	seen := map[time.Duration]bool{}
	for i := 0; i < 20; i++ {
		seen[b.Delay(2)] = true
	}
	assert.Greater(t, len(seen), 1, "jitter should produce varying delays across calls")
}

func TestBackoffZeroValueUsesDefaults(t *testing.T) {
	t.Parallel()

	b := &transport.Backoff{}
	d := b.Delay(0)
	assert.Greater(t, d, time.Duration(0))
	assert.LessOrEqual(t, d, transport.DefaultBackoffMax)
}
