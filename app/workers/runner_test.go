package workers

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSignaturePeriodicJobsRegistered(t *testing.T) {
	t.Parallel()
	kinds := PeriodicJobKinds()
	assert.Contains(t, kinds, KindSignaturesTail)
	assert.Contains(t, kinds, KindSignaturesRetain)
	specs := signaturePeriodicSpecs()
	byKind := map[string]time.Duration{}
	for _, spec := range specs {
		byKind[spec.args.Kind()] = spec.interval
	}
	assert.Equal(t, 5*time.Second, byKind[KindSignaturesTail])
	assert.Equal(t, time.Hour, byKind[KindSignaturesRetain])
	jobs := SignaturePeriodicJobs()
	assert.Len(t, jobs, 2)
}

func TestBlockedIP(t *testing.T) {
	t.Parallel()
	cases := []struct {
		ip      string
		blocked bool
	}{
		{"127.0.0.1", true},
		{"10.0.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true},
		{"8.8.8.8", false},
	}
	for _, tc := range cases {
		if got := blockedIP(net.ParseIP(tc.ip)); got != tc.blocked {
			t.Fatalf("blockedIP(%s) = %v, want %v", tc.ip, got, tc.blocked)
		}
	}
}

func TestAssertSafeWebhookTargetBlocksPrivateHost(t *testing.T) {
	t.Parallel()
	u := mustParseURL("http://127.0.0.1/hook")
	if err := assertSafeWebhookTarget(u); err == nil {
		t.Fatal("expected loopback host to be blocked")
	}
}

func TestAssertSafeWebhookTargetBlocksMetadataIP(t *testing.T) {
	t.Parallel()
	u := mustParseURL("http://169.254.169.254/latest/meta-data")
	if err := assertSafeWebhookTarget(u); err == nil {
		t.Fatal("expected link-local metadata IP to be blocked")
	}
}

func TestAssertSafeWebhookTargetAllowsPublicHost(t *testing.T) {
	t.Parallel()
	u := mustParseURL("https://example.com/hook")
	if err := assertSafeWebhookTarget(u); err != nil {
		t.Fatalf("expected public host to pass literal check: %v", err)
	}
}
