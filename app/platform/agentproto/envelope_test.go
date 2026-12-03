package agentproto_test

import (
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewEnvelope(t *testing.T) {
	t.Parallel()

	env := agentproto.NewEnvelope(agentproto.TypeHello, "control", nil)
	assert.Equal(t, agentproto.TypeHello, env.Type)
	assert.Equal(t, "control", env.Topic)
	assert.NotNil(t, env.Payload)
	assert.False(t, env.TS.IsZero())
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		env  agentproto.Envelope
	}{
		{"hello", agentproto.NewEnvelope(agentproto.TypeHello, "control", map[string]any{"agent_id": "a1"})},
		{"welcome", agentproto.NewEnvelope(agentproto.TypeWelcome, "control", map[string]any{"session_id": "s1"})},
		{"heartbeat", agentproto.NewEnvelope(agentproto.TypeHeartbeat, "control", nil)},
		{"command", agentproto.NewEnvelope(agentproto.TypeCommand, "control", map[string]any{"op": "ping"})},
		{"event", agentproto.NewEnvelope(agentproto.TypeEvent, "events", map[string]any{"kind": "test"})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			data, err := agentproto.Encode(tc.env)
			require.NoError(t, err)

			got, err := agentproto.Decode(data)
			require.NoError(t, err)
			assert.Equal(t, tc.env.Type, got.Type)
			assert.Equal(t, tc.env.Topic, got.Topic)
		})
	}
}

func TestDisjointMessageTypes(t *testing.T) {
	t.Parallel()

	types := []string{
		agentproto.TypeHello,
		agentproto.TypeWelcome,
		agentproto.TypeHeartbeat,
		agentproto.TypeHeartbeatAck,
		agentproto.TypeCommand,
		agentproto.TypeCommandResult,
		agentproto.TypeEvent,
		agentproto.TypeError,
	}
	seen := make(map[string]struct{}, len(types))
	for _, ty := range types {
		require.True(t, strings.HasPrefix(ty, "agent."), "type %q must be namespaced under agent.*", ty)
		_, dup := seen[ty]
		require.False(t, dup, "duplicate message type %q", ty)
		seen[ty] = struct{}{}
	}
	assert.Len(t, seen, len(types))
}

func TestDecodeRejectsMissingType(t *testing.T) {
	t.Parallel()

	_, err := agentproto.Decode([]byte(`{"topic":"control"}`))
	require.Error(t, err)
}

func TestDecodeRejectsOversizedFrame(t *testing.T) {
	t.Parallel()

	huge := strings.Repeat("a", agentproto.MaxEnvelopeBytes+1)
	_, err := agentproto.Decode([]byte(huge))
	require.Error(t, err)
}

func TestEncodeRejectsOversizedPayload(t *testing.T) {
	t.Parallel()

	env := agentproto.NewEnvelope(agentproto.TypeEvent, "events", map[string]any{
		"kind": strings.Repeat("x", agentproto.MaxEnvelopeBytes+1),
	})
	_, err := agentproto.Encode(env)
	require.Error(t, err)
}

func TestPayloadRoundTrip(t *testing.T) {
	t.Parallel()

	env := agentproto.NewEnvelope(agentproto.TypeCommand, "control", nil)
	env, err := env.WithPayload(agentproto.CommandPayload{
		CommandID: "c1",
		Op:        "ping",
		Args:      map[string]any{"n": 1},
	})
	require.NoError(t, err)

	got, err := agentproto.DecodePayload[agentproto.CommandPayload](env)
	require.NoError(t, err)
	assert.Equal(t, "c1", got.CommandID)
	assert.Equal(t, "ping", got.Op)
}
