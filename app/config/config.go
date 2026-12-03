// Package config loads and validates the runtime kcaddy.yaml configuration.
package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"gopkg.in/yaml.v3"
)

//go:embed default.yaml
var defaultYAML []byte

// DefaultYAML returns the embedded default configuration bytes.
func DefaultYAML() []byte {
	return append([]byte(nil), defaultYAML...)
}

// DefaultOutputPath is where a missing config file is written on first run.
const DefaultOutputPath = "config/kcaddy.yaml"

// Config is the shared runtime configuration for CLI and HTTP.
type Config struct {
	// AuthMode is "solo" or "team". Required — fail-closed — in
	// product binaries; Validate rejects it unset or unrecognised.
	AuthMode      string              `yaml:"auth_mode" validate:"required,oneof=solo team"`
	Server        ServerConfig        `yaml:"server" validate:"required"`
	Security      SecurityConfig      `yaml:"security"`
	Log           LogConfig           `yaml:"log" validate:"required"`
	Observability ObservabilityConfig `yaml:"observability"`
	Database      DatabaseConfig      `yaml:"database"`
	Portal        PortalConfig        `yaml:"portal"`
	DevConsole    DevConsoleConfig    `yaml:"dev_console"`
}

// DevConsoleConfig holds the opt-in DEV console listener: a second embedded
// console build served on its own port against the same mgmt back-end.
type DevConsoleConfig struct {
	// Bind is the DEV console listen address (host:port). Empty (the default)
	// disables it: no listener, no extra port. KCADDY_DEV_CONSOLE_BIND
	// overrides this value whenever the variable is set, including to empty.
	Bind string `yaml:"bind"`
}

// AuthModeSolo is the single-operator auth mode: no SeedDevAccounts, forced
// password change on the generated admin password, no WebAuthn/TOTP routes.
const AuthModeSolo = "solo"

// AuthModeTeam is the full-stack auth mode (WebAuthn/TOTP, dev seed data).
const AuthModeTeam = "team"

// PortalConfig holds settings for the separate portal listener.
type PortalConfig struct {
	// Bind is the listen address for the portal HTTP server (default 127.0.0.1:9080).
	Bind string `yaml:"bind"`
	// AllowPublicBind permits a non-loopback portal.bind (e.g. 0.0.0.0).
	// The server refuses to start without this flag when bind is not loopback.
	AllowPublicBind bool `yaml:"allow_public_bind"`
}

// DatabaseConfig holds PostgreSQL connection settings.
// When URL is empty the server operates in in-memory mode (deprecated; removed at completion).
type DatabaseConfig struct {
	// URL is the PostgreSQL connection string. Set via DATABASE_URL env override.
	URL            string `yaml:"url"`
	MaxConns       int32  `yaml:"max_conns" validate:"gte=0"`
	MigrateOnStart bool   `yaml:"migrate_on_start"`
}

// ServerConfig holds HTTP listener settings.
type ServerConfig struct {
	Host      string `yaml:"host" validate:"required,hostname_or_ip"`
	Port      int    `yaml:"port" validate:"min=1,max=65535"`
	Transport string `yaml:"transport" validate:"omitempty,oneof=http https"`
	SSLMode   string `yaml:"ssl_mode" validate:"omitempty,eq=none"`
	GlobalRPS int32  `yaml:"global_rps" validate:"gte=0"`
	// AllowPublicMgmtLogs permits live GET /api/v1/mgmt/logs bodies when Host is
	// non-loopback. Default false — loopback-only for PII-rich authless logs.
	AllowPublicMgmtLogs bool `yaml:"allow_public_mgmt_logs"`
	// AllowPublicMgmtControl permits config write + control endpoints when Host is
	// non-loopback. Independent of KCADDY_MGMT_ALLOW_NON_LOOPBACK.
	AllowPublicMgmtControl bool `yaml:"allow_public_mgmt_control"`
}

// SecurityConfig holds lockout, rate-limit, and password policy settings.
type SecurityConfig struct {
	LockoutThreshold int32                `yaml:"lockout_threshold" validate:"gte=0"`
	RateLimitRPS     int32                `yaml:"rate_limit_rps" validate:"gte=0"`
	PasswordPolicy   PasswordPolicyConfig `yaml:"password_policy"`
}

// PasswordPolicyConfig holds password complexity requirements.
type PasswordPolicyConfig struct {
	MinLength           int32 `yaml:"min_length" validate:"gte=0"`
	MinCharacterClasses int32 `yaml:"min_character_classes" validate:"gte=0,lte=4"`
	MinStrengthScore    int32 `yaml:"min_strength_score" validate:"gte=0,lte=4"`
}

// LogConfig holds structured logging settings.
type LogConfig struct {
	Level string `yaml:"level" validate:"required,oneof=debug info warn error"`
}

// ObservabilityConfig holds probe and metrics settings.
type ObservabilityConfig struct {
	Metrics MetricsConfig `yaml:"metrics"`
}

// MetricsConfig holds Prometheus scrape endpoint settings.
type MetricsConfig struct {
	Enabled bool   `yaml:"enabled"`
	Path    string `yaml:"path" validate:"required_if=Enabled true,omitempty,startswith=/"`
}

// LoadResult describes how configuration was resolved.
type LoadResult struct {
	Config    *Config
	Path      string
	Generated bool
}

var (
	// ErrInvalidConfig indicates validation failed after parsing.
	ErrInvalidConfig = errors.New("invalid configuration")

	validate = newValidator()
)

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	_ = v.RegisterValidation("hostname_or_ip", validateHostnameOrIP)
	return v
}

func validateHostnameOrIP(fl validator.FieldLevel) bool {
	host := fl.Field().String()
	if strings.TrimSpace(host) == "" {
		return false
	}
	if host == "0.0.0.0" {
		return true
	}
	if net.ParseIP(host) != nil {
		return true
	}
	return isHostname(host)
}

// Load resolves configuration from explicitPath or search paths, generating
// DefaultOutputPath when no file exists. KCADDY_CONFIG env sets explicit path when
// --config is empty. DATABASE_URL env overrides database.url.
func Load(explicitPath string) (*LoadResult, error) {
	if explicitPath == "" {
		if p := os.Getenv("KCADDY_CONFIG"); p != "" {
			explicitPath = p
		}
	}

	path, generated, err := resolvePath(explicitPath)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	cfg, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}

	cfg.applyDatabaseDefaults()
	cfg.applyServerDefaults()
	cfg.applySecurityDefaults()
	cfg.applyPortalDefaults()

	// DATABASE_URL env override.
	if dbURL := os.Getenv("DATABASE_URL"); dbURL != "" {
		cfg.Database.URL = dbURL
	}

	if host := os.Getenv("KCADDY_SERVER_HOST"); host != "" {
		cfg.Server.Host = host
	}

	// KCADDY_DEV_CONSOLE_BIND overrides dev_console.bind whenever it is set,
	// including to empty (which disables the DEV console listener).
	if bind, ok := os.LookupEnv("KCADDY_DEV_CONSOLE_BIND"); ok {
		cfg.DevConsole.Bind = bind
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config %q: %w", path, err)
	}

	return &LoadResult{
		Config:    cfg,
		Path:      path,
		Generated: generated,
	}, nil
}

// Parse unmarshals YAML into Config.
//
// Unknown-key rejection uses a single documented path: yaml.Decoder with
// KnownFields(true). Do not reintroduce hand-maintained allow-maps.
func Parse(data []byte) (*Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, formatDecodeError(err)
	}

	return &cfg, nil
}

// formatDecodeError maps yaml KnownFields failures to a stable unknown-key message.
func formatDecodeError(err error) error {
	msg := err.Error()
	const marker = "field "
	const suffix = " not found in type"
	if i := strings.Index(msg, marker); i >= 0 {
		rest := msg[i+len(marker):]
		if j := strings.Index(rest, suffix); j >= 0 {
			field := rest[:j]
			return fmt.Errorf("unknown config key %q", field)
		}
	}
	return err
}

// Validate checks field values after strict key parsing using struct tags and
// go-playground/validator, plus portal bind rules that need runtime net checks.
func (c *Config) Validate() error {
	// Normalize case-insensitive enums before tag validation (matcher is case-sensitive).
	c.Server.Transport = strings.ToLower(c.Server.Transport)
	c.Server.SSLMode = strings.ToLower(c.Server.SSLMode)
	c.Log.Level = strings.ToLower(c.Log.Level)

	var issues []string

	if err := validate.Struct(c); err != nil {
		var errs validator.ValidationErrors
		if errors.As(err, &errs) {
			for _, fe := range errs {
				issues = append(issues, formatValidationError(fe))
			}
		} else {
			issues = append(issues, err.Error())
		}
	}

	if bind := c.Portal.Bind; bind != "" {
		host, _, err := net.SplitHostPort(bind)
		if err != nil {
			issues = append(issues, fmt.Sprintf("portal.bind %q is not a valid host:port", bind))
		} else {
			ip := net.ParseIP(host)
			if !c.Portal.AllowPublicBind && (ip == nil || !ip.IsLoopback()) {
				issues = append(issues, fmt.Sprintf("portal.bind %q is not a loopback address; set portal.allow_public_bind: true to allow", bind))
			}
		}
	}

	if issue := c.devConsoleBindIssue(); issue != "" {
		issues = append(issues, issue)
	}

	if len(issues) > 0 {
		return fmt.Errorf("%w: %s", ErrInvalidConfig, strings.Join(issues, "; "))
	}

	return nil
}

// devConsoleBindIssue returns the validation problem with dev_console.bind, or
// "" when it is unset or acceptable. A non-loopback DEV bind is refused while
// server.host is loopback, so every server.host-keyed mgmt gate (control, live
// logs, FS mutations) evaluates the same on both listeners.
func (c *Config) devConsoleBindIssue() string {
	bind := c.DevConsole.Bind
	if bind == "" {
		return ""
	}
	host, portStr, err := net.SplitHostPort(bind)
	port, portErr := strconv.ParseUint(portStr, 10, 16)
	if err != nil || host == "" || portErr != nil || port == 0 {
		return fmt.Sprintf("dev_console.bind %q is not a valid host:port (port 1-65535)", bind)
	}
	if int(port) == c.Server.Port {
		if strings.EqualFold(host, c.Server.Host) {
			return fmt.Sprintf("dev_console.bind %q must not reuse server.port %d on the same host", bind, c.Server.Port)
		}
		// Any two loopback hosts count as the same host (127.0.0.1, ::1,
		// localhost, ::ffff:127.0.0.1, 127.0.0.2): a browser going to
		// localhost:<server.port> must never land on the DEV console, and a
		// DEV bind must never be what stops the main listener from starting.
		if IsLoopbackListenHost(host) && c.ServerHostIsLoopback() {
			return fmt.Sprintf(
				"dev_console.bind %q must not reuse server.port %d: it and server.host %q are both loopback; pick another port for dev_console.bind",
				bind, c.Server.Port, c.Server.Host,
			)
		}
	}
	if !IsLoopbackListenHost(host) && c.ServerHostIsLoopback() {
		return fmt.Sprintf(
			"dev_console.bind %q is not a loopback address but server.host %q is; a non-loopback dev_console.bind requires a non-loopback server.host",
			bind, c.Server.Host,
		)
	}
	return ""
}

func formatValidationError(fe validator.FieldError) string {
	ns := fe.Namespace()
	// Strip leading "Config." from validator namespace for YAML-ish paths.
	path := strings.TrimPrefix(ns, "Config.")
	path = toYAMLPath(path)

	switch fe.Tag() {
	case "required":
		if path == "auth_mode" {
			return "auth_mode is required (solo or team) — fail-closed, D046"
		}
		return fmt.Sprintf("%s is required", path)
	case "oneof":
		if path == "auth_mode" {
			return fmt.Sprintf("auth_mode must be %q or %q, got %q", AuthModeSolo, AuthModeTeam, fe.Value())
		}
		return fmt.Sprintf("%s must be one of: %s", path, strings.ReplaceAll(fe.Param(), " ", ", "))
	case "eq":
		if path == "server.ssl_mode" {
			return "server.ssl_mode must be none (SSL certificate management not yet supported)"
		}
		return fmt.Sprintf("%s must equal %s", path, fe.Param())
	case "min", "max", "gte", "lte":
		switch path {
		case "server.port":
			return "server.port must be between 1 and 65535"
		case "server.global_rps":
			return "server.global_rps must be >= 0"
		case "security.lockout_threshold":
			return "security.lockout_threshold must be >= 0"
		case "security.rate_limit_rps":
			return "security.rate_limit_rps must be >= 0"
		case "security.password_policy.min_length":
			return "security.password_policy.min_length must be >= 0"
		case "security.password_policy.min_character_classes":
			return "security.password_policy.min_character_classes must be between 0 and 4"
		case "security.password_policy.min_strength_score":
			return "security.password_policy.min_strength_score must be between 0 and 4"
		}
		return fmt.Sprintf("%s failed %s=%s", path, fe.Tag(), fe.Param())
	case "startswith":
		return fmt.Sprintf("%s must start with %s", path, fe.Param())
	case "hostname_or_ip":
		return "server.host must be a valid IP or hostname"
	case "required_if":
		if path == "observability.metrics.path" {
			return "observability.metrics.path is required when metrics are enabled"
		}
		return fmt.Sprintf("%s is required", path)
	default:
		return fmt.Sprintf("%s failed validation (%s)", path, fe.Tag())
	}
}

// toYAMLPath converts validator namespace segments (Go field names) to yaml tag paths.
func toYAMLPath(ns string) string {
	names := map[string]string{
		"AuthMode":               "auth_mode",
		"Server":                 "server",
		"Security":               "security",
		"PasswordPolicy":         "password_policy",
		"LockoutThreshold":       "lockout_threshold",
		"RateLimitRPS":           "rate_limit_rps",
		"MinLength":              "min_length",
		"MinCharacterClasses":    "min_character_classes",
		"MinStrengthScore":       "min_strength_score",
		"Log":                    "log",
		"Level":                  "level",
		"Observability":          "observability",
		"Metrics":                "metrics",
		"Enabled":                "enabled",
		"Path":                   "path",
		"Database":               "database",
		"MaxConns":               "max_conns",
		"MigrateOnStart":         "migrate_on_start",
		"URL":                    "url",
		"Portal":                 "portal",
		"Bind":                   "bind",
		"AllowPublicBind":        "allow_public_bind",
		"Host":                   "host",
		"Port":                   "port",
		"Transport":              "transport",
		"SSLMode":                "ssl_mode",
		"GlobalRPS":              "global_rps",
		"AllowPublicMgmtLogs":    "allow_public_mgmt_logs",
		"AllowPublicMgmtControl": "allow_public_mgmt_control",
	}
	parts := strings.Split(ns, ".")
	for i, p := range parts {
		if y, ok := names[p]; ok {
			parts[i] = y
		} else {
			parts[i] = strings.ToLower(p)
		}
	}
	return strings.Join(parts, ".")
}

// PortalAddress returns the portal listener address.
func (c *Config) PortalAddress() string {
	if c.Portal.Bind == "" {
		return "127.0.0.1:9080"
	}
	return c.Portal.Bind
}

// DevConsoleAddress returns the DEV console listen address, or "" when the
// DEV console listener is disabled (the default).
func (c *Config) DevConsoleAddress() string {
	if c == nil {
		return ""
	}
	return c.DevConsole.Bind
}

// CheckDevConsoleBoundAddr is the post-bind half of the dev_console.bind
// loopback rule. Validate trusts a name such as "localhost" to resolve to
// loopback; this checks the address the DEV console listener was really bound
// to. While server.host is loopback it must be a loopback IP, otherwise the
// server.host-keyed mgmt gates would treat a publicly reachable listener as
// loopback.
func (c *Config) CheckDevConsoleBoundAddr(bound net.Addr) error {
	if !c.ServerHostIsLoopback() {
		return nil
	}
	if tcp, ok := bound.(*net.TCPAddr); ok && tcp != nil && tcp.IP.IsLoopback() {
		return nil
	}
	return fmt.Errorf(
		"dev_console.bind %q was bound to non-loopback address %v while server.host %q is loopback",
		c.DevConsole.Bind, bound, c.Server.Host,
	)
}

// Address returns the HTTP listen address.
func (c *Config) Address() string {
	return net.JoinHostPort(c.Server.Host, fmt.Sprintf("%d", c.Server.Port))
}

// IsLoopbackListenHost reports whether host is a loopback bind target suitable
// for authless mgmt. Empty host is treated as non-loopback.
func IsLoopbackListenHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}

// CheckAuthlessMgmtBind refuses non-loopback listen when authless mgmt is mounted
// unless KCADDY_MGMT_ALLOW_NON_LOOPBACK=1.
func CheckAuthlessMgmtBind(host string) error {
	if IsLoopbackListenHost(host) {
		return nil
	}
	if os.Getenv("KCADDY_MGMT_ALLOW_NON_LOOPBACK") == "1" {
		return nil
	}
	return fmt.Errorf(
		"refusing non-loopback listen %q with authless mgmt routes; set host to 127.0.0.1/::1 or KCADDY_MGMT_ALLOW_NON_LOOPBACK=1",
		host,
	)
}

// ServerHostIsLoopback reports whether server.host is a loopback IP (or localhost).
func (c *Config) ServerHostIsLoopback() bool {
	if c == nil {
		return false
	}
	host := strings.TrimSpace(c.Server.Host)
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// MgmtLogsBindAllowsLiveBodies is the gate: live /mgmt/logs bodies require
// loopback server.host or explicit server.allow_public_mgmt_logs.
func (c *Config) MgmtLogsBindAllowsLiveBodies() bool {
	if c == nil {
		return false
	}
	if c.Server.AllowPublicMgmtLogs {
		return true
	}
	return c.ServerHostIsLoopback()
}

// EnvMgmtAllowFSMutations is the escape hatch for FS mutations on non-loopback bind.
const EnvMgmtAllowFSMutations = "KCADDY_MGMT_ALLOW_FS_MUTATIONS"

// MgmtFsMutationsAllowed reports whether mutating /mgmt/files* operations are permitted
// for the given listen host. Loopback always allowed; non-loopback requires escape env.
func MgmtFsMutationsAllowed(host string) bool {
	if IsLoopbackListenHost(host) {
		return true
	}
	return os.Getenv(EnvMgmtAllowFSMutations) == "1"
}

// CheckMgmtFsMutationsBind refuses non-loopback listen for FS mutations unless escape set.
func CheckMgmtFsMutationsBind(host string) error {
	if MgmtFsMutationsAllowed(host) {
		return nil
	}
	return fmt.Errorf(
		"refusing FS mutations on non-loopback listen %q; set host to 127.0.0.1/::1 or %s=1",
		host,
		EnvMgmtAllowFSMutations,
	)
}

// MgmtFsMutationsEscapeActive reports whether the FS mutation bind escape is in effect.
func MgmtFsMutationsEscapeActive(host string) bool {
	return !IsLoopbackListenHost(host) && os.Getenv(EnvMgmtAllowFSMutations) == "1"
}

// MgmtControlBindAllows is the gate: config write + control require
// loopback server.host or explicit server.allow_public_mgmt_control — never the
// KCADDY_MGMT_ALLOW_NON_LOOPBACK read escape alone.
func (c *Config) MgmtControlBindAllows() bool {
	if c == nil {
		return false
	}
	if c.Server.AllowPublicMgmtControl {
		return true
	}
	return c.ServerHostIsLoopback()
}

// GenerateDefault writes the embedded default YAML to path, creating parent dirs.
func GenerateDefault(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(path, defaultYAML, 0o644); err != nil {
		return fmt.Errorf("write default config: %w", err)
	}
	return nil
}

func resolvePath(explicitPath string) (path string, generated bool, err error) {
	if explicitPath != "" {
		if _, statErr := os.Stat(explicitPath); statErr != nil {
			if os.IsNotExist(statErr) {
				return "", false, fmt.Errorf("config file not found: %q", explicitPath)
			}
			return "", false, fmt.Errorf("stat config %q: %w", explicitPath, statErr)
		}
		return explicitPath, false, nil
	}

	candidates := []string{"kcaddy.yaml", DefaultOutputPath}
	if home, herr := ResolveHome(); herr == nil && home != "" {
		hp := filepath.Join(home, "config", "kcaddy.yaml")
		if _, statErr := os.Stat(hp); statErr == nil {
			return hp, false, nil
		}
	}
	for _, candidate := range candidates {
		if _, statErr := os.Stat(candidate); statErr == nil {
			return candidate, false, nil
		}
	}

	if err := GenerateDefault(DefaultOutputPath); err != nil {
		return "", false, err
	}
	return DefaultOutputPath, true, nil
}

// applyDatabaseDefaults fills database settings from embedded default.yaml when the
// loaded file predates and omits the database block (MaxConns stays zero).
func (c *Config) applyDatabaseDefaults() {
	if c.Database.MaxConns > 0 {
		return
	}
	def, err := Parse(defaultYAML)
	if err != nil {
		return
	}
	c.Database.MaxConns = def.Database.MaxConns
	c.Database.MigrateOnStart = def.Database.MigrateOnStart
}

// applyServerDefaults fills server extension fields added in when absent.
func (c *Config) applyServerDefaults() {
	def, err := Parse(defaultYAML)
	if err != nil {
		return
	}
	if c.Server.Transport == "" {
		c.Server.Transport = def.Server.Transport
	}
	if c.Server.SSLMode == "" {
		c.Server.SSLMode = def.Server.SSLMode
	}
	if c.Server.GlobalRPS == 0 {
		c.Server.GlobalRPS = def.Server.GlobalRPS
	}
}

// applyPortalDefaults sets portal.bind when omitted.
func (c *Config) applyPortalDefaults() {
	if c.Portal.Bind == "" {
		c.Portal.Bind = "127.0.0.1:9080"
	}
}

// applySecurityDefaults fills security fields added in when absent.
func (c *Config) applySecurityDefaults() {
	if c.Security.LockoutThreshold > 0 || c.Security.RateLimitRPS > 0 ||
		c.Security.PasswordPolicy.MinLength > 0 {
		return
	}
	def, err := Parse(defaultYAML)
	if err != nil {
		return
	}
	c.Security = def.Security
}

func isHostname(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if part == "" || len(part) > 63 {
			return false
		}
	}
	return true
}
