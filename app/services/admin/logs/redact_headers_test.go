package logs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactHeaders(t *testing.T) {
	out := RedactHeaders(map[string]string{
		"Authorization": "Bearer secret",
		"User-Agent":    "curl/8",
		"Cookie":        "kcaddy_access=abc",
	})
	require.Equal(t, "[redacted]", out["Authorization"])
	require.Equal(t, "curl/8", out["User-Agent"])
	require.Equal(t, "[redacted]", out["Cookie"])
}

func TestBuildRequestParams(t *testing.T) {
	params := BuildRequestParams("/api/v1/users?page=2", map[string]string{
		"User-Agent":    "test",
		"Authorization": "Bearer x",
	})
	require.Equal(t, "2", params["page"])
	require.Equal(t, "test", params["header:User-Agent"])
	require.Equal(t, "[redacted]", params["header:Authorization"])
}
