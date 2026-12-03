package scaffold

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssertNoAbsoluteCopy_FailClosed(t *testing.T) {
	err := assertNoAbsoluteCopy([]PlanEntry{
		{Rel: "app/ok.go", Action: ActionCopy},
		{Rel: ".env", Action: ActionCopy},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "absolute deny")
	assert.Contains(t, err.Error(), ".env")

	require.NoError(t, assertNoAbsoluteCopy([]PlanEntry{
		{Rel: ".env", Action: ActionDeny},
		{Rel: "secrets/x", Action: ActionDeny},
		{Rel: "app/ok.go", Action: ActionCopy},
	}))
}
