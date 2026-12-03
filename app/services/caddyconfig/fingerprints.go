package caddyconfig

import (
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

var fingerprintsAllowedKeys = map[string]bool{
	"ja4h": true,
}

// DefaultFingerprintsConfig returns the fingerprints object used when fingerprints: is omitted.
func DefaultFingerprintsConfig() FingerprintsConfig {
	return FingerprintsConfig{JA4H: false}
}

func decodeFingerprints(n *yaml.Node, bag *IssueBag) *FingerprintsConfig {
	cfg := DefaultFingerprintsConfig()
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "" || n.Value == "null") {
		return &cfg
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "fingerprints", Message: "must be a mapping", Code: "fingerprints.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return &cfg
	}

	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		key := k.Value
		if !fingerprintsAllowedKeys[key] {
			bag.Add(Issue{
				Path: "fingerprints." + key, Message: "unknown key", Code: "fingerprints.unknown_key",
				Line: k.Line, Column: k.Column, Received: key, ReceivedKind: "string",
			})
			continue
		}
		switch key {
		case "ja4h":
			if b := decodeFingerprintsJA4H(v, bag); b != nil {
				cfg.JA4H = *b
			}
		}
	}
	return &cfg
}

func decodeFingerprintsJA4H(n *yaml.Node, bag *IssueBag) *bool {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: "fingerprints.ja4h", Message: "must be a boolean", Code: "fingerprints.ja4h_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	switch n.Value {
	case "true", "True", "yes":
		b := true
		return &b
	case "false", "False", "no":
		b := false
		return &b
	default:
		bag.Add(Issue{
			Path: "fingerprints.ja4h", Message: "must be a boolean", Code: "fingerprints.ja4h_type",
			Received: n.Value, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return nil
	}
}

// isHTTPHeaderToken reports whether s is a valid header-name token (letters/digits/-/_).
func isHTTPHeaderToken(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			continue
		case r == '-' || r == '_':
			continue
		default:
			return false
		}
	}
	return true
}

// isReservedJA4UpstreamHeader reports reserved canonical/synthetic JA4 header names (case-insensitive).
func isReservedJA4UpstreamHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "ja4" || lower == "ja4h" {
		return true
	}
	return strings.HasPrefix(lower, "x-kcaddy-ja4-")
}

func decodeJA4UpstreamHeader(n *yaml.Node, path string, bag *IssueBag) string {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: path, Message: "must be a string", Code: "sites.ja4_upstream_header_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return ""
	}
	raw := n.Value
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		bag.Add(Issue{
			Path: path, Message: "must be a non-empty header name", Code: "sites.ja4_upstream_header_empty",
			Received: raw, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return ""
	}
	if !isHTTPHeaderToken(trimmed) {
		bag.Add(Issue{
			Path: path, Message: "must be a header token (letters, digits, '-', '_')",
			Code:     "sites.ja4_upstream_header_invalid",
			Received: trimmed, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return ""
	}
	if isReservedJA4UpstreamHeader(trimmed) {
		bag.Add(Issue{
			Path: path, Message: "header name is reserved (Ja4/Ja4h/X-KCaddy-Ja4-*)",
			Code:     "sites.ja4_upstream_header_reserved",
			Received: trimmed, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return ""
	}
	return trimmed
}
