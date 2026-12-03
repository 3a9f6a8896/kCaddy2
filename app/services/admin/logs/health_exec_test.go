package logs

import (
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/stretchr/testify/require"
)

func TestPortScanRequiresPorts(t *testing.T) {
	status, results, out := portScan("127.0.0.1", nil)
	require.Equal(t, api.Failed, status)
	require.Nil(t, results)
	require.NotNil(t, out)
}

func TestPortScanLocalhost(t *testing.T) {
	ports := []int32{65529}
	status, results, out := portScan("127.0.0.1", &ports)
	require.NotNil(t, out)
	require.NotNil(t, results)
	require.Len(t, *results, 1)
	_ = status
}

func TestCurlStreamRequiresTarget(t *testing.T) {
	status, out := curlStream("")
	require.Equal(t, api.Failed, status)
	require.NotNil(t, out)
}

func TestTracerouteWaiver(t *testing.T) {
	kind := api.HealthCheckResultKindTraceroute
	result := runRealHealthCheck(api.HealthCheckRequest{Kind: api.HealthCheckRequestKind(kind)})
	require.Equal(t, api.Partial, result.Status)
	require.NotNil(t, result.Output)
}
