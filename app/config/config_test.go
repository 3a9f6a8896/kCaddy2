package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse_validDefault(t *testing.T) {
	cfg, err := Parse(defaultYAML)
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	assert.Equal(t, "127.0.0.1", cfg.Server.Host)
	assert.Equal(t, 7770, cfg.Server.Port)
}

func TestParse_unknownTopLevelKey(t *testing.T) {
	_, err := Parse([]byte("app:\n  foo: bar\nserver:\n  host: 127.0.0.1\n  port: 8080\nlog:\n  level: info\nobservability:\n  metrics:\n    enabled: true\n    path: /metrics\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown config key "app"`)
}

func TestParse_unknownNestedKey(t *testing.T) {
	_, err := Parse([]byte("server:\n  host: 127.0.0.1\n  port: 8080\n  tls: true\nlog:\n  level: info\nobservability:\n  metrics:\n    enabled: true\n    path: /metrics\n"))
	require.Error(t, err)
	// KnownFields reports the leaf key name (single unknown-key path).
	assert.Contains(t, err.Error(), `unknown config key "tls"`)
}

func TestValidate_invalidPort(t *testing.T) {
	cfg := &Config{
		AuthMode: AuthModeTeam,
		Server:   ServerConfig{Host: "127.0.0.1", Port: 0},
		Log:      LogConfig{Level: "info"},
		Observability: ObservabilityConfig{
			Metrics: MetricsConfig{Enabled: true, Path: "/metrics"},
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidConfig)
	assert.Contains(t, err.Error(), "server.port")
}

func TestLoad_generatesDefaultWhenMissing(t *testing.T) {
	dir := t.TempDir()
	oldWD, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(oldWD) })

	result, err := Load("")
	require.NoError(t, err)
	assert.True(t, result.Generated)
	assert.Equal(t, DefaultOutputPath, result.Path)

	_, statErr := os.Stat(filepath.Join(dir, DefaultOutputPath))
	require.NoError(t, statErr)
}

func TestLoad_explicitMissingPath(t *testing.T) {
	_, err := Load("/does/not/exist/kcaddy.yaml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestParse_validDefault_newFields(t *testing.T) {
	cfg, err := Parse(defaultYAML)
	require.NoError(t, err)
	assert.Equal(t, "http", cfg.Server.Transport)
	assert.Equal(t, "none", cfg.Server.SSLMode)
	assert.Equal(t, int32(500), cfg.Server.GlobalRPS)
	assert.Equal(t, int32(5), cfg.Security.LockoutThreshold)
	assert.Equal(t, int32(100), cfg.Security.RateLimitRPS)
	assert.Equal(t, int32(12), cfg.Security.PasswordPolicy.MinLength)
	assert.Equal(t, int32(3), cfg.Security.PasswordPolicy.MinCharacterClasses)
	assert.Equal(t, int32(3), cfg.Security.PasswordPolicy.MinStrengthScore)
}

func TestValidate_invalidTransport(t *testing.T) {
	cfg := &Config{
		AuthMode: AuthModeTeam,
		Server:   ServerConfig{Host: "127.0.0.1", Port: 8080, Transport: "ftp", SSLMode: "none"},
		Security: SecurityConfig{
			LockoutThreshold: 5,
			RateLimitRPS:     100,
			PasswordPolicy:   PasswordPolicyConfig{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3},
		},
		Log:           LogConfig{Level: "info"},
		Observability: ObservabilityConfig{Metrics: MetricsConfig{Enabled: true, Path: "/metrics"}},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidConfig)
	assert.Contains(t, err.Error(), "transport")
}

func TestValidate_invalidSSLMode(t *testing.T) {
	cfg := &Config{
		AuthMode: AuthModeTeam,
		Server:   ServerConfig{Host: "127.0.0.1", Port: 8080, Transport: "http", SSLMode: "tls"},
		Security: SecurityConfig{
			LockoutThreshold: 5,
			RateLimitRPS:     100,
			PasswordPolicy:   PasswordPolicyConfig{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3},
		},
		Log:           LogConfig{Level: "info"},
		Observability: ObservabilityConfig{Metrics: MetricsConfig{Enabled: true, Path: "/metrics"}},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidConfig)
	assert.Contains(t, err.Error(), "ssl_mode")
}

func TestValidate_negativeGlobalRPS(t *testing.T) {
	cfg := &Config{
		AuthMode: AuthModeTeam,
		Server:   ServerConfig{Host: "127.0.0.1", Port: 8080, Transport: "http", SSLMode: "none", GlobalRPS: -1},
		Security: SecurityConfig{
			LockoutThreshold: 5,
			RateLimitRPS:     100,
			PasswordPolicy:   PasswordPolicyConfig{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3},
		},
		Log:           LogConfig{Level: "info"},
		Observability: ObservabilityConfig{Metrics: MetricsConfig{Enabled: true, Path: "/metrics"}},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global_rps")
}

func TestValidate_invalidPasswordPolicy(t *testing.T) {
	cfg := &Config{
		AuthMode: AuthModeTeam,
		Server:   ServerConfig{Host: "127.0.0.1", Port: 8080, Transport: "http", SSLMode: "none"},
		Security: SecurityConfig{
			LockoutThreshold: 5,
			RateLimitRPS:     100,
			PasswordPolicy:   PasswordPolicyConfig{MinLength: 12, MinCharacterClasses: 5, MinStrengthScore: 3},
		},
		Log:           LogConfig{Level: "info"},
		Observability: ObservabilityConfig{Metrics: MetricsConfig{Enabled: true, Path: "/metrics"}},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "min_character_classes")
}

func TestParse_unknownSecurityKey(t *testing.T) {
	yaml := "server:\n  host: 127.0.0.1\n  port: 8080\nsecurity:\n  bad_key: 1\nlog:\n  level: info\n"
	_, err := Parse([]byte(yaml))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown config key "bad_key"`)
}

func TestValidate_authModeRequired(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Host: "127.0.0.1", Port: 8080, Transport: "http", SSLMode: "none"},
		Security: SecurityConfig{
			LockoutThreshold: 5,
			RateLimitRPS:     100,
			PasswordPolicy:   PasswordPolicyConfig{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3},
		},
		Log:           LogConfig{Level: "info"},
		Observability: ObservabilityConfig{Metrics: MetricsConfig{Enabled: true, Path: "/metrics"}},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidConfig)
	assert.Contains(t, err.Error(), "auth_mode is required")
}

func TestValidate_authModeInvalidValue(t *testing.T) {
	cfg := &Config{
		AuthMode: "admin",
		Server:   ServerConfig{Host: "127.0.0.1", Port: 8080, Transport: "http", SSLMode: "none"},
		Security: SecurityConfig{
			LockoutThreshold: 5,
			RateLimitRPS:     100,
			PasswordPolicy:   PasswordPolicyConfig{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3},
		},
		Log:           LogConfig{Level: "info"},
		Observability: ObservabilityConfig{Metrics: MetricsConfig{Enabled: true, Path: "/metrics"}},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), `auth_mode must be "solo" or "team"`)
}

func TestValidate_authModeSoloAccepted(t *testing.T) {
	cfg := &Config{
		AuthMode: AuthModeSolo,
		Server:   ServerConfig{Host: "127.0.0.1", Port: 8080, Transport: "http", SSLMode: "none"},
		Security: SecurityConfig{
			LockoutThreshold: 5,
			RateLimitRPS:     100,
			PasswordPolicy:   PasswordPolicyConfig{MinLength: 12, MinCharacterClasses: 3, MinStrengthScore: 3},
		},
		Log:           LogConfig{Level: "info"},
		Observability: ObservabilityConfig{Metrics: MetricsConfig{Enabled: true, Path: "/metrics"}},
	}
	assert.NoError(t, cfg.Validate())
}

func TestParse_validDefault_authModeTeam(t *testing.T) {
	cfg, err := Parse(defaultYAML)
	require.NoError(t, err)
	assert.Equal(t, AuthModeTeam, cfg.AuthMode)
}

func TestApplySecurityDefaults(t *testing.T) {
	cfg := &Config{}
	cfg.applySecurityDefaults()
	assert.Equal(t, int32(5), cfg.Security.LockoutThreshold)
	assert.Equal(t, int32(100), cfg.Security.RateLimitRPS)
	assert.Equal(t, int32(12), cfg.Security.PasswordPolicy.MinLength)
}

// Golden tests for valid OK, unknown key, type/range validation errors.
func TestGolden_configValidation(t *testing.T) {
	validYAML := string(defaultYAML)

	tests := []struct {
		name    string
		yaml    string
		wantErr string
		parse   bool // true = error at Parse; false = error at Validate
	}{
		{
			name: "valid_default_ok",
			yaml: validYAML,
		},
		{
			name:    "unknown_top_level_key",
			yaml:    "auth_mode: team\nserver:\n  host: 127.0.0.1\n  port: 8080\nlog:\n  level: info\nextra: true\n",
			wantErr: `unknown config key "extra"`,
			parse:   true,
		},
		{
			name:    "unknown_nested_key",
			yaml:    "auth_mode: team\nserver:\n  host: 127.0.0.1\n  port: 8080\n  mystery: 1\nlog:\n  level: info\n",
			wantErr: `unknown config key "mystery"`,
			parse:   true,
		},
		{
			name:    "type_error_port_string",
			yaml:    "auth_mode: team\nserver:\n  host: 127.0.0.1\n  port: not-a-number\nlog:\n  level: info\n",
			wantErr: "cannot unmarshal",
			parse:   true,
		},
		{
			name:    "range_error_port",
			yaml:    "auth_mode: team\nserver:\n  host: 127.0.0.1\n  port: 99999\n  transport: http\n  ssl_mode: none\nlog:\n  level: info\n",
			wantErr: "server.port",
		},
		{
			name:    "range_error_password_classes",
			yaml:    "auth_mode: team\nserver:\n  host: 127.0.0.1\n  port: 8080\n  transport: http\n  ssl_mode: none\nsecurity:\n  lockout_threshold: 5\n  rate_limit_rps: 100\n  password_policy:\n    min_length: 12\n    min_character_classes: 9\n    min_strength_score: 3\nlog:\n  level: info\n",
			wantErr: "min_character_classes",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Parse([]byte(tc.yaml))
			if tc.parse {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			err = cfg.Validate()
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrInvalidConfig)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// Regression: e2e:preflight copies config/kcaddy.yaml.example → config/kcaddy.yaml
// before db:seed. Example must stay Parse+Validate-clean (auth_mode required).
func TestExampleConfig_parsesAndValidates(t *testing.T) {
	root := findGoModRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "config", "kcaddy.yaml.example"))
	require.NoError(t, err)

	cfg, err := Parse(raw)
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	assert.Equal(t, AuthModeTeam, cfg.AuthMode)
}

func findGoModRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found walking up from test cwd")
		}
		dir = parent
	}
}
