package caddyconfig

// SchemaJSON returns a JSON Schema document describing the implemented redirector slice.
func SchemaJSON() string {
	return `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://kcaddy.local/schemas/kcaddy-redirector-pl037-helpers.json",
  "title": "kCaddy redirector config (PL-037 full)",
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "force_rebuild": { "type": "boolean" },
    "paths": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "root": { "type": "string" },
        "config_dir": { "type": "string" },
        "www": { "type": "string" },
        "log": { "type": "string" },
        "storage": { "type": "string" },
        "assets": { "type": "string" }
      }
    },
    "coraza": {
      "type": "object",
      "additionalProperties": false,
      "description": "Forced Coraza audit logger tuning only (no enabled/off/engine/SecRuleEngine).",
      "properties": {
        "crs_enabled": { "type": "boolean", "default": false },
        "request_body_access": { "type": "boolean", "default": false },
        "audit_log_parts": { "type": "string", "default": "ABCFHZ" },
        "audit_log_relevant_status": {
          "type": "string",
          "description": "Reserved/docs-only; unused while SecAuditEngine On"
        },
        "crs_version_pin": {
          "type": "string",
          "description": "CRS pack version embedded in the image (read-only/status)"
        },
        "rotation": {
          "type": "object",
          "additionalProperties": false,
          "properties": {
            "max_size_mb": { "type": "integer", "minimum": 1, "default": 100 },
            "keep": { "type": "integer", "minimum": 1, "default": 7 },
            "retain_days": { "type": "integer", "minimum": 1, "default": 14 },
            "dir_mode": { "type": "string", "default": "0750" }
          }
        }
      }
    },
    "fingerprints": {
      "type": "object",
      "additionalProperties": false,
      "description": "Optional fingerprint toggles. JA4 remains forced inject; ja4h enables HTTP JA4H module emit.",
      "properties": {
        "ja4h": { "type": "boolean", "default": false }
      }
    },
    "honeypot": {
      "type": "object",
      "additionalProperties": false,
      "description": "Honeypot trap + signature recording. Omitted → observe, /honeypot, no sites, remote_ip, User-Agent, retain_days 30.",
      "properties": {
        "mode": { "type": "string", "enum": ["block", "observe"], "default": "observe" },
        "trigger_path": { "type": "string", "default": "/honeypot" },
        "sites": {
          "oneOf": [
            { "const": "all" },
            { "type": "array", "items": { "type": "string" } }
          ]
        },
        "ip_source": { "type": "string", "enum": ["remote_ip", "client_ip"], "default": "remote_ip" },
        "ua_header": { "type": "string", "default": "User-Agent" },
        "retain_days": { "type": "integer", "minimum": 1, "default": 30 }
      }
    },
    "helpers": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "headers": {
          "type": "object",
          "additionalProperties": {
            "type": "object",
            "additionalProperties": false,
            "properties": {
              "set": { "type": "array", "items": { "type": "string" } },
              "strip": { "type": "array", "items": { "type": "string" } },
              "defer": { "type": "boolean" }
            }
          }
        },
        "filters": {
          "type": "object",
          "additionalProperties": {
            "type": "object",
            "additionalProperties": false,
            "required": ["type", "kind"],
            "properties": {
              "type": { "enum": ["blacklist", "whitelist"] },
              "kind": { "enum": ["ip", "ua"] },
              "list": { "type": "array", "items": { "type": "string" } },
              "list_file": { "type": "string" },
              "source": {
                "oneOf": [
                  { "type": "string", "enum": ["remote_ip", "client_ip"] },
                  { "type": "array", "items": { "type": "string", "enum": ["remote_ip", "client_ip"] } }
                ]
              }
            }
          }
        },
        "matchers": {
          "type": "object",
          "propertyNames": { "pattern": "^[A-Za-z_][A-Za-z0-9_]*$" },
          "additionalProperties": {
            "oneOf": [
              { "type": "array", "minItems": 1, "items": { "type": "object" } },
              {
                "type": "object",
                "additionalProperties": false,
                "required": ["clauses"],
                "properties": {
                  "name": { "type": "string", "pattern": "^[A-Za-z_][A-Za-z0-9_]*$" },
                  "clauses": { "type": "array", "minItems": 1, "items": { "type": "object" } }
                }
              }
            ]
          }
        },
        "reverse_proxy": {
          "type": "object",
          "propertyNames": { "pattern": "^[A-Za-z_][A-Za-z0-9_]*$" },
          "additionalProperties": {
            "type": "object",
            "additionalProperties": false,
            "required": ["uri"],
            "properties": {
              "matcher": { "type": "string" },
              "uri": { "type": "string", "minLength": 1 },
              "transport": {
                "type": "object",
                "additionalProperties": false,
                "properties": {
                  "mode": { "const": "http" },
                  "tls_insecure_skip_verify": { "type": "boolean" },
                  "tls_server_name": { "type": "string" },
                  "custom_config": { "type": "string" }
                }
              },
              "header_up": {
                "type": "object",
                "additionalProperties": false,
                "properties": {
                  "set": { "type": "array", "items": { "type": "string" } },
                  "strip": { "type": "array", "items": { "type": "string" } }
                }
              },
              "header_down": {
                "type": "object",
                "additionalProperties": false,
                "properties": {
                  "set": { "type": "array", "items": { "type": "string" } },
                  "strip": { "type": "array", "items": { "type": "string" } }
                }
              },
              "custom_config": { "type": "string" },
              "matchers_templates": {
                "oneOf": [
                  { "type": "string" },
                  { "type": "array", "items": { "type": "string" } }
                ]
              },
              "handle_response": {
                "oneOf": [
                  { "type": "object" },
                  { "type": "array", "items": { "type": "object" } }
                ]
              }
            }
          }
        }
      }
    },
    "Caddyfile": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "import_folders": { "type": "array", "items": { "type": "string" } },
        "filters_templates": { "type": "array", "items": { "type": "string" } },
        "matchers_templates": {
          "oneOf": [
            { "type": "string" },
            { "type": "array", "items": { "type": "string" } }
          ]
        },
        "headers_template": { "type": "string" },
        "reverse_proxy_template": { "type": "string" },
        "custom_caddyfile": { "type": "string" },
        "custom_caddyfile_asset_path": { "type": "string" },
        "handle": { "type": "array", "items": { "type": "object" } },
        "log": { "type": "object" },
        "tls": {},
        "http": { "type": "object" },
        "respond": { "type": "object" },
        "rewrites": { "type": "array" },
        "error": {},
        "encode": { "type": "string" },
        "auto_https": { "type": "string" },
        "response_matcher": { "type": "string" },
        "custom_config": { "type": "string" },
        "default_page": { "type": "string" },
        "trusted_proxies": {
          "type": "object",
          "additionalProperties": false,
          "required": ["ranges"],
          "properties": {
            "ranges": { "type": "array", "minItems": 1, "items": { "type": "string" } },
            "headers": { "type": "array", "items": { "type": "string" } },
            "strict": { "type": "boolean", "default": true }
          }
        }
      }
    },
    "sites": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["domains", "sitename"],
        "properties": {
          "domains": {},
          "sitename": { "type": "string" },
          "group": { "type": "string" },
          "enable": { "type": "boolean" },
          "http": { "type": "object" },
          "respond": { "type": "object" },
          "encode": { "type": "string" },
          "root": { "type": "object" },
          "reverse_proxy_template": { "type": "string" },
          "handle": { "type": "array", "items": { "type": "object" } },
          "headers_template": { "type": "string" },
          "filters_templates": { "type": "array", "items": { "type": "string" } },
          "matchers_templates": {},
          "tls": {},
          "response_matcher": { "type": "string" },
          "rewrites": { "type": "array" },
          "custom_config": { "type": "string" },
          "log": { "type": "object" },
          "error": {},
          "ja4_upstream_header": {
            "type": "string",
            "minLength": 1,
            "description": "Trusted CDN/proxy JA4 header name; reserved Ja4/Ja4h/X-KCaddy-Ja4-* rejected"
          },
          "honeypot": {
            "type": "object",
            "additionalProperties": false,
            "properties": {
              "ua_header": { "type": "string", "minLength": 1 }
            }
          }
        }
      }
    }
  }
}
`
}
