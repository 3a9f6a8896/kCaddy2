package engagement

import (
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/stretchr/testify/require"
)

func TestConfirmFromData(t *testing.T) {
	require.False(t, confirmFromData(nil))
	data := &api.BackupPayload_Data{
		AdditionalProperties: map[string][]map[string]interface{}{
			"confirm_overwrite": {{}},
		},
	}
	require.True(t, confirmFromData(data))
}

func TestMapUUID(t *testing.T) {
	id, err := mapUUID(map[string]interface{}{"id": "550e8400-e29b-41d4-a716-446655440000"}, "id")
	require.NoError(t, err)
	require.Equal(t, "550e8400-e29b-41d4-a716-446655440000", id.String())
}
