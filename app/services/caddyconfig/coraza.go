package caddyconfig

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Default Coraza tuning values.
const (
	DefaultCorazaAuditLogParts = "ABCFHZ"
	DefaultCorazaMaxSizeMB     = 100
	DefaultCorazaKeep          = 7
	DefaultCorazaRetainDays    = 14
	DefaultCorazaDirMode       = "0750"
)

// Keys that would recreate an Off/enable switch — rejected under coraza:.
var corazaForbiddenKeys = map[string]bool{
	"enabled":       true,
	"off":           true,
	"engine":        true,
	"secruleengine": true,
}

var corazaAllowedKeys = map[string]bool{
	"crs_enabled":               true,
	"request_body_access":       true,
	"audit_log_parts":           true,
	"rotation":                  true,
	"audit_log_relevant_status": true,
	"crs_version_pin":           true,
}

var corazaRotationAllowed = map[string]bool{
	"max_size_mb": true,
	"keep":        true,
	"retain_days": true,
	"dir_mode":    true,
}

// DefaultCorazaConfig returns the tuning object used when coraza: is omitted.
func DefaultCorazaConfig() CorazaConfig {
	return CorazaConfig{
		CRSEnabled:        false,
		RequestBodyAccess: false,
		AuditLogParts:     DefaultCorazaAuditLogParts,
		Rotation: CorazaRotation{
			MaxSizeMB:  DefaultCorazaMaxSizeMB,
			Keep:       DefaultCorazaKeep,
			RetainDays: DefaultCorazaRetainDays,
			DirMode:    DefaultCorazaDirMode,
		},
	}
}

func applyCorazaDefaults(c *CorazaConfig) {
	if c.AuditLogParts == "" {
		c.AuditLogParts = DefaultCorazaAuditLogParts
	}
	if c.Rotation.MaxSizeMB == 0 {
		c.Rotation.MaxSizeMB = DefaultCorazaMaxSizeMB
	}
	if c.Rotation.Keep == 0 {
		c.Rotation.Keep = DefaultCorazaKeep
	}
	if c.Rotation.RetainDays == 0 {
		c.Rotation.RetainDays = DefaultCorazaRetainDays
	}
	if c.Rotation.DirMode == "" {
		c.Rotation.DirMode = DefaultCorazaDirMode
	}
}

func decodeCoraza(n *yaml.Node, bag *IssueBag) *CorazaConfig {
	cfg := DefaultCorazaConfig()
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "" || n.Value == "null") {
		return &cfg
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "coraza", Message: "must be a mapping", Code: "coraza.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return &cfg
	}

	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		key := k.Value
		lower := strings.ToLower(key)
		if corazaForbiddenKeys[lower] {
			bag.Add(Issue{
				Path:    "coraza." + key,
				Message: "coraza: rejects enabled/off/engine/SecRuleEngine knobs (forced logger is tuning-only)",
				Code:    "coraza.forbidden_key",
				Line:    k.Line, Column: k.Column, Received: key, ReceivedKind: "string",
			})
			continue
		}
		if !corazaAllowedKeys[key] {
			bag.Add(Issue{
				Path: "coraza." + key, Message: "unknown key", Code: "coraza.unknown_key",
				Line: k.Line, Column: k.Column, Received: key, ReceivedKind: "string",
			})
			continue
		}
		switch key {
		case "crs_enabled":
			if b := decodeBoolPtr(v, "coraza.crs_enabled", bag); b != nil {
				cfg.CRSEnabled = *b
			}
		case "request_body_access":
			if b := decodeBoolPtr(v, "coraza.request_body_access", bag); b != nil {
				cfg.RequestBodyAccess = *b
			}
		case "audit_log_parts":
			if v.Kind != yaml.ScalarNode {
				bag.Add(Issue{
					Path: "coraza.audit_log_parts", Message: "must be a string", Code: "coraza.type",
					Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
				})
				continue
			}
			cfg.AuditLogParts = v.Value
		case "audit_log_relevant_status":
			if v.Kind != yaml.ScalarNode {
				bag.Add(Issue{
					Path: "coraza.audit_log_relevant_status", Message: "must be a string", Code: "coraza.type",
					Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
				})
				continue
			}
			cfg.AuditLogRelevantStatus = v.Value
		case "crs_version_pin":
			if v.Kind != yaml.ScalarNode {
				bag.Add(Issue{
					Path: "coraza.crs_version_pin", Message: "must be a string", Code: "coraza.type",
					Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
				})
				continue
			}
			cfg.CRSVersionPin = v.Value
		case "rotation":
			cfg.Rotation = decodeCorazaRotation(v, bag)
		}
	}
	applyCorazaDefaults(&cfg)
	return &cfg
}

func decodeCorazaRotation(n *yaml.Node, bag *IssueBag) CorazaRotation {
	r := DefaultCorazaConfig().Rotation
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "null") {
		return r
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "coraza.rotation", Message: "must be a mapping", Code: "coraza.rotation_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return r
	}
	// Start unset so defaults fill missing fields; track which ints were present.
	var (
		maxSet, keepSet, retainSet bool
		maxVal, keepVal, retainVal int
		dirMode                    string
		dirSet                     bool
	)
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !corazaRotationAllowed[k.Value] {
			bag.Add(Issue{
				Path: "coraza.rotation." + k.Value, Message: "unknown key", Code: "coraza.rotation_unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value, ReceivedKind: "string",
			})
			continue
		}
		switch k.Value {
		case "max_size_mb":
			if n, ok := decodePositiveInt(v, "coraza.rotation.max_size_mb", bag); ok {
				maxVal, maxSet = n, true
			}
		case "keep":
			if n, ok := decodePositiveInt(v, "coraza.rotation.keep", bag); ok {
				keepVal, keepSet = n, true
			}
		case "retain_days":
			if n, ok := decodePositiveInt(v, "coraza.rotation.retain_days", bag); ok {
				retainVal, retainSet = n, true
			}
		case "dir_mode":
			if v.Kind != yaml.ScalarNode {
				bag.Add(Issue{
					Path: "coraza.rotation.dir_mode", Message: "must be a string", Code: "coraza.type",
					Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
				})
				continue
			}
			dirMode, dirSet = v.Value, true
		}
	}
	if maxSet {
		r.MaxSizeMB = maxVal
	}
	if keepSet {
		r.Keep = keepVal
	}
	if retainSet {
		r.RetainDays = retainVal
	}
	if dirSet {
		r.DirMode = dirMode
	}
	return r
}

func decodePositiveInt(n *yaml.Node, path string, bag *IssueBag) (int, bool) {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: path, Message: "must be an integer", Code: "coraza.type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return 0, false
	}
	v, err := strconv.Atoi(n.Value)
	if err != nil {
		bag.Add(Issue{
			Path: path, Message: "must be an integer", Code: "coraza.type",
			Received: n.Value, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return 0, false
	}
	if v <= 0 {
		bag.Add(Issue{
			Path: path, Message: "must be a positive integer", Code: "coraza.positive_int",
			Received: n.Value, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return 0, false
	}
	return v, true
}

func validateCoraza(c *CorazaConfig, bag *IssueBag) {
	if c == nil {
		return
	}
	if strings.TrimSpace(c.AuditLogParts) == "" {
		bag.Add(Issue{
			Path: "coraza.audit_log_parts", Message: "must be a non-empty string",
			Code: "coraza.audit_log_parts", Received: c.AuditLogParts, ReceivedKind: "string",
		})
	}
	if c.Rotation.MaxSizeMB <= 0 {
		bag.Add(Issue{
			Path: "coraza.rotation.max_size_mb", Message: "must be a positive integer",
			Code: "coraza.positive_int", Received: fmt.Sprintf("%d", c.Rotation.MaxSizeMB), ReceivedKind: "int",
		})
	}
	if c.Rotation.Keep <= 0 {
		bag.Add(Issue{
			Path: "coraza.rotation.keep", Message: "must be a positive integer",
			Code: "coraza.positive_int", Received: fmt.Sprintf("%d", c.Rotation.Keep), ReceivedKind: "int",
		})
	}
	if c.Rotation.RetainDays <= 0 {
		bag.Add(Issue{
			Path: "coraza.rotation.retain_days", Message: "must be a positive integer",
			Code: "coraza.positive_int", Received: fmt.Sprintf("%d", c.Rotation.RetainDays), ReceivedKind: "int",
		})
	}
	if strings.TrimSpace(c.Rotation.DirMode) == "" {
		bag.Add(Issue{
			Path: "coraza.rotation.dir_mode", Message: "must be a non-empty octal mode string",
			Code: "coraza.dir_mode", Received: c.Rotation.DirMode, ReceivedKind: "string",
		})
	}
}
