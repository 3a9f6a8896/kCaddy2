package config

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// devConsoleConfig returns the embedded default with server.host/port and
// dev_console.bind replaced.
func devConsoleConfig(t *testing.T, serverHost string, serverPort int, bind string) *Config {
	t.Helper()
	cfg, err := Parse(defaultYAML)
	require.NoError(t, err)
	cfg.Server.Host = serverHost
	cfg.Server.Port = serverPort
	cfg.DevConsole.Bind = bind
	return cfg
}

// The DEV console is opt-in: the shipped default opens no second listener.
func TestDevConsole_disabledByDefault(t *testing.T) {
	cfg, err := Parse(defaultYAML)
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	assert.Equal(t, "", cfg.DevConsoleAddress())

	// A config file that predates the block stays valid and disabled.
	legacy, err := Parse([]byte(strings.Split(string(defaultYAML), "dev_console:")[0]))
	require.NoError(t, err)
	require.NoError(t, legacy.Validate())
	assert.Equal(t, "", legacy.DevConsoleAddress())

	var nilCfg *Config
	assert.Equal(t, "", nilCfg.DevConsoleAddress())
}

func TestValidate_devConsoleBind(t *testing.T) {
	tests := []struct {
		name       string
		serverHost string
		bind       string
		wantErr    []string // substrings; empty = accepted
	}{
		{name: "loopback_dev_loopback_server", serverHost: "127.0.0.1", bind: "127.0.0.1:7771"},
		{name: "public_dev_public_server", serverHost: "0.0.0.0", bind: "0.0.0.0:7771"},
		{name: "loopback_dev_public_server", serverHost: "0.0.0.0", bind: "127.0.0.1:7771"},
		{name: "same_port_other_host", serverHost: "0.0.0.0", bind: "127.0.0.1:7770"},
		{
			name: "public_dev_loopback_server", serverHost: "127.0.0.1", bind: "0.0.0.0:7771",
			wantErr: []string{"dev_console.bind", "server.host"},
		},
		{
			name: "hostname_dev_loopback_server", serverHost: "127.0.0.1", bind: "example.test:7771",
			wantErr: []string{"dev_console.bind", "server.host"},
		},
		{name: "malformed_no_port", serverHost: "127.0.0.1", bind: "127.0.0.1", wantErr: []string{"dev_console.bind"}},
		{name: "malformed_not_hostport", serverHost: "127.0.0.1", bind: "not a bind", wantErr: []string{"dev_console.bind"}},
		{name: "malformed_empty_host", serverHost: "0.0.0.0", bind: ":7771", wantErr: []string{"dev_console.bind"}},
		{name: "malformed_port_name", serverHost: "127.0.0.1", bind: "127.0.0.1:http", wantErr: []string{"dev_console.bind"}},
		{name: "port_zero", serverHost: "127.0.0.1", bind: "127.0.0.1:0", wantErr: []string{"dev_console.bind"}},
		{name: "port_too_large", serverHost: "127.0.0.1", bind: "127.0.0.1:65536", wantErr: []string{"dev_console.bind"}},
		{
			name: "same_port_same_host", serverHost: "127.0.0.1", bind: "127.0.0.1:7770",
			wantErr: []string{"dev_console.bind", "server.port"},
		},
		// Same port on another loopback family or spelling: a browser going to
		// localhost:<server.port> could land on the DEV console, or the DEV bind
		// would make the main listener fail to start.
		{
			name: "same_port_loopback_ipv6", serverHost: "127.0.0.1", bind: "[::1]:7770",
			wantErr: []string{"dev_console.bind", "server.port"},
		},
		{
			name: "same_port_loopback_localhost", serverHost: "127.0.0.1", bind: "localhost:7770",
			wantErr: []string{"dev_console.bind", "server.port"},
		},
		{
			name: "same_port_loopback_v4_mapped", serverHost: "127.0.0.1", bind: "[::ffff:127.0.0.1]:7770",
			wantErr: []string{"dev_console.bind", "server.port"},
		},
		{
			name: "same_port_loopback_other_v4", serverHost: "127.0.0.1", bind: "127.0.0.2:7770",
			wantErr: []string{"dev_console.bind", "server.port"},
		},
		{
			name: "same_port_loopback_server_ipv6", serverHost: "::1", bind: "127.0.0.1:7770",
			wantErr: []string{"dev_console.bind", "server.port"},
		},
		{
			name: "same_port_loopback_server_localhost", serverHost: "localhost", bind: "[::1]:7770",
			wantErr: []string{"dev_console.bind", "server.port"},
		},
		{name: "other_port_loopback_ipv6", serverHost: "127.0.0.1", bind: "[::1]:7771"},
		{name: "other_port_loopback_localhost", serverHost: "127.0.0.1", bind: "localhost:7771"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := devConsoleConfig(t, tc.serverHost, 7770, tc.bind)
			err := cfg.Validate()
			if len(tc.wantErr) == 0 {
				require.NoError(t, err)
				assert.Equal(t, tc.bind, cfg.DevConsoleAddress())
				return
			}
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrInvalidConfig)
			for _, want := range tc.wantErr {
				assert.Contains(t, err.Error(), want)
			}
		})
	}
}

// Validate trusts a name such as "localhost" to resolve to loopback; the
// post-bind check looks at the address the DEV listener really got.
func TestCheckDevConsoleBoundAddr(t *testing.T) {
	tcp := func(ip string) net.Addr { return &net.TCPAddr{IP: net.ParseIP(ip), Port: 7771} }
	tests := []struct {
		name       string
		serverHost string
		bound      net.Addr
		wantErr    bool
	}{
		{name: "loopback_server_bound_v4_loopback", serverHost: "127.0.0.1", bound: tcp("127.0.0.1")},
		{name: "loopback_server_bound_other_v4_loopback", serverHost: "127.0.0.1", bound: tcp("127.0.0.2")},
		{name: "loopback_server_bound_v6_loopback", serverHost: "127.0.0.1", bound: tcp("::1")},
		{name: "loopback_server_bound_v4_mapped_loopback", serverHost: "localhost", bound: tcp("::ffff:127.0.0.1")},
		{name: "loopback_server_bound_lan", serverHost: "127.0.0.1", bound: tcp("192.168.1.10"), wantErr: true},
		{name: "localhost_server_bound_lan", serverHost: "localhost", bound: tcp("10.0.0.5"), wantErr: true},
		{name: "v6_loopback_server_bound_public_v6", serverHost: "::1", bound: tcp("2001:db8::1"), wantErr: true},
		{name: "loopback_server_bound_wildcard_v4", serverHost: "127.0.0.1", bound: tcp("0.0.0.0"), wantErr: true},
		{name: "loopback_server_bound_wildcard_v6", serverHost: "127.0.0.1", bound: tcp("::"), wantErr: true},
		{name: "loopback_server_bound_no_ip", serverHost: "127.0.0.1", bound: &net.TCPAddr{Port: 7771}, wantErr: true},
		{name: "loopback_server_bound_not_tcp", serverHost: "127.0.0.1", bound: &net.UnixAddr{Name: "x.sock", Net: "unix"}, wantErr: true},
		{name: "loopback_server_bound_nil", serverHost: "127.0.0.1", bound: nil, wantErr: true},
		{name: "public_server_bound_lan", serverHost: "0.0.0.0", bound: tcp("192.168.1.10")},
		{name: "public_server_bound_wildcard", serverHost: "0.0.0.0", bound: tcp("0.0.0.0")},
		{name: "public_server_bound_loopback", serverHost: "0.0.0.0", bound: tcp("127.0.0.1")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := devConsoleConfig(t, tc.serverHost, 7770, "localhost:7771")
			err := cfg.CheckDevConsoleBoundAddr(tc.bound)
			if !tc.wantErr {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "dev_console.bind")
			assert.Contains(t, err.Error(), "server.host")
			assert.Contains(t, err.Error(), "loopback")
		})
	}
}

func TestLoad_devConsoleBindEnvOverride(t *testing.T) {
	const envKey = "KCADDY_DEV_CONSOLE_BIND"
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "kcaddy.yaml")
	fileYAML := strings.Replace(string(DefaultYAML()), `bind: ""`, `bind: "127.0.0.1:7771"`, 1)
	require.Contains(t, fileYAML, `bind: "127.0.0.1:7771"`)
	require.NoError(t, os.WriteFile(cfgPath, []byte(fileYAML), 0o644))
	t.Setenv("DATABASE_URL", "")
	t.Setenv("KCADDY_SERVER_HOST", "")

	t.Run("unset_env_keeps_file_value", func(t *testing.T) {
		t.Setenv(envKey, "") // registers restore of the caller's value
		require.NoError(t, os.Unsetenv(envKey))
		result, err := Load(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1:7771", result.Config.DevConsoleAddress())
	})

	t.Run("env_overrides_file_value", func(t *testing.T) {
		t.Setenv(envKey, "127.0.0.1:7999")
		result, err := Load(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1:7999", result.Config.DevConsoleAddress())
	})

	t.Run("empty_env_disables", func(t *testing.T) {
		t.Setenv(envKey, "")
		result, err := Load(cfgPath)
		require.NoError(t, err)
		assert.Equal(t, "", result.Config.DevConsoleAddress())
	})

	t.Run("env_value_is_validated", func(t *testing.T) {
		t.Setenv(envKey, "0.0.0.0:7999")
		_, err := Load(cfgPath)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidConfig)
		assert.Contains(t, err.Error(), "dev_console.bind")
		assert.Contains(t, err.Error(), "server.host")
	})
}
