package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func testConfig() *config.Config {
	cfg, err := config.Parse(config.DefaultYAML())
	if err != nil {
		panic(err)
	}
	return cfg
}

func TestProbeEndpoints(t *testing.T) {
	logger := zap.NewNop()
	server := httpapi.New(testConfig(), logger)

	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	for _, path := range []string{"/livez", "/healthz", "/readyz"} {
		resp, err := http.Get(ts.URL + path)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode, path)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	logger := zap.NewNop()
	server := httpapi.New(testConfig(), logger)

	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/metrics")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
