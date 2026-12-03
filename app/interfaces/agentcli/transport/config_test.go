package transport_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/agentcli/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigFromEnvDisabledWhenUnset(t *testing.T) {
	t.Setenv("KCADDY_MGT_URL", "")
	t.Setenv("KCADDY_AGENT_TOKEN", "")

	_, ok := transport.ConfigFromEnv()
	assert.False(t, ok)
}

func TestConfigFromEnvRequiresBothURLAndToken(t *testing.T) {
	t.Setenv("KCADDY_MGT_URL", "wss://mgt.example/api/v1/agents/ws")
	t.Setenv("KCADDY_AGENT_TOKEN", "")
	_, ok := transport.ConfigFromEnv()
	assert.False(t, ok)

	t.Setenv("KCADDY_MGT_URL", "")
	t.Setenv("KCADDY_AGENT_TOKEN", "tok")
	_, ok = transport.ConfigFromEnv()
	assert.False(t, ok)
}

func TestConfigFromEnvEnabled(t *testing.T) {
	t.Setenv("KCADDY_MGT_URL", "wss://mgt.example/api/v1/agents/ws")
	t.Setenv("KCADDY_AGENT_TOKEN", "tok")
	t.Setenv("KCADDY_AGENT_ID", "agent-1")

	cfg, ok := transport.ConfigFromEnv()
	require.True(t, ok)
	assert.Equal(t, "wss://mgt.example/api/v1/agents/ws", cfg.MgtURL)
	assert.Equal(t, "tok", cfg.Token)
	assert.Equal(t, "agent-1", cfg.AgentID)
	assert.Positive(t, cfg.DialTimeout)
	assert.Positive(t, cfg.HelloTimeout)
	assert.Positive(t, cfg.OutboxBuffer)
}

func TestConfigWithDefaults(t *testing.T) {
	cfg := transport.Config{}.WithDefaults()
	assert.Equal(t, transport.DefaultDialTimeout, cfg.DialTimeout)
	assert.Equal(t, transport.DefaultHelloTimeout, cfg.HelloTimeout)
	assert.Equal(t, transport.DefaultOutboxBuffer, cfg.OutboxBuffer)
	assert.Equal(t, "dev", cfg.Version)
}
