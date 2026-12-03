package caddyconfig

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeTriggerPath_W3Parity(t *testing.T) {
	assert.Equal(t, "/honeypot", SanitizeTriggerPath(""))
	assert.Equal(t, "/honeypot/edge-v1", SanitizeTriggerPath("/honeypot/edge-v1"))
	assert.Equal(t, "/honeypot/bad_", SanitizeTriggerPath("/honeypot/bad*"))
}

func TestTriggerMatches_usesSanitizedPrefix(t *testing.T) {
	h := HoneypotConfig{TriggerPath: "/honeypot/ok-path"}
	assert.True(t, h.TriggerMatches("/honeypot/ok-path/deep"))
}

func TestApplyHoneypotOverlayField_modeAndRetain(t *testing.T) {
	h := DefaultHoneypotConfig()
	var bag IssueBag
	ApplyHoneypotOverlayField(&h, "mode", "banana", &bag)
	ApplyHoneypotOverlayField(&h, "retain_days", -5, &bag)
	codes := map[string]bool{}
	for _, iss := range bag.Items() {
		codes[iss.Code] = true
	}
	assert.True(t, codes["honeypot.mode_value"])
	assert.True(t, codes["honeypot.retain_days_range"])
}
