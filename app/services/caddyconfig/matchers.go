package caddyconfig

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var matcherAtNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var matcherClauseKeys = map[string]bool{
	"host": true, "path": true, "path_regexp": true, "query": true, "method": true,
	"header": true, "header_regexp": true, "protocol": true, "remote_ip": true,
	"client_ip": true, "status": true, "file": true, "not": true, "expression": true,
	"vars": true, "vars_regexp": true,
}

func isProfileName(s string) bool {
	return matcherAtNameRE.MatchString(s)
}

func matchersTemplatesGlobSafe(s, path string, bag *IssueBag) {
	if strings.Contains(s, "/") || strings.Contains(s, `\`) || strings.Contains(s, "..") {
		bag.Add(Issue{
			Path: path, Message: "matchers_templates glob must be a single basename pattern (no slashes, no ..)",
			Code: "matchers.templates_glob", Received: s, ReceivedKind: "string",
		})
	}
}

// ValidateMatchersTemplates ports config_schema._validate_matchers_templates_field
// plus path-safety Musts (reject / \ .. on any string form).
func ValidateMatchersTemplates(value any, fieldPath string, bag *IssueBag) {
	if value == nil {
		return
	}
	switch v := value.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			bag.Add(Issue{
				Path: fieldPath, Message: "must be a non-empty string when set",
				Code: "matchers.templates_empty", ReceivedKind: "string",
			})
			return
		}
		if strings.Contains(s, "/") || strings.Contains(s, `\`) || strings.Contains(s, "..") {
			matchersTemplatesGlobSafe(s, fieldPath, bag)
			return
		}
		if s == "*" {
			return
		}
		if strings.Contains(s, "*") || strings.Contains(s, "?") {
			return
		}
		bag.Add(Issue{
			Path: fieldPath, Message: "when a string, use '*' or a glob with * or ?",
			Code: "matchers.templates_string", Received: v, ReceivedKind: "string",
		})
	case []string:
		for i, item := range v {
			p := fmt.Sprintf("%s[%d]", fieldPath, i)
			it := strings.TrimSpace(item)
			if it == "" {
				bag.Add(Issue{Path: p, Message: "must be a non-empty string", Code: "matchers.templates_item", ReceivedKind: "string"})
				continue
			}
			if strings.Contains(it, "/") || strings.Contains(it, `\`) || strings.Contains(it, "..") {
				matchersTemplatesGlobSafe(it, p, bag)
				continue
			}
			if it == "*" || strings.Contains(it, "*") || strings.Contains(it, "?") {
				matchersTemplatesGlobSafe(it, p, bag)
			}
			// plain profile key — cross-ref checked in
		}
	default:
		bag.Add(Issue{
			Path: fieldPath, Message: "must be a string or list of strings",
			Code: "matchers.templates_type", ReceivedKind: fmt.Sprintf("%T", value),
		})
	}
}

func decodeMatchersMap(n *yaml.Node, bag *IssueBag) map[string]MatcherProfile {
	out := map[string]MatcherProfile{}
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "null") {
		return out
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "helpers.matchers", Message: "must be a mapping", Code: "matchers.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		nameNode, valNode := n.Content[i], n.Content[i+1]
		name := nameNode.Value
		path := "helpers.matchers." + name
		if !isProfileName(name) {
			bag.Add(Issue{
				Path: path, Message: "profile key must match ^[A-Za-z_][A-Za-z0-9_]*$",
				Code: "matcher.profile_name", Received: name, ReceivedKind: "string",
				Line: nameNode.Line, Column: nameNode.Column,
			})
		}
		prof, ok := decodeMatcherProfile(valNode, path, bag)
		if ok {
			out[name] = prof
		}
	}
	return out
}

var matcherProfileKeys = map[string]bool{"name": true, "clauses": true}

func decodeMatcherProfile(n *yaml.Node, path string, bag *IssueBag) (MatcherProfile, bool) {
	var p MatcherProfile
	switch n.Kind {
	case yaml.SequenceNode:
		p.Clauses = decodeClauseList(n, path, bag)
		if len(p.Clauses) == 0 {
			bag.Add(Issue{Path: path, Message: "matcher profile must contain at least one clause", Code: "matcher.empty"})
		}
		return p, true
	case yaml.MappingNode:
		hasClauses, hasName := false, false
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			if k == "clauses" {
				hasClauses = true
			}
			if k == "name" {
				hasName = true
			}
		}
		if !hasClauses && !hasName {
			bag.Add(Issue{
				Path: path, Message: "must be a list of clause objects, or { name?: str, clauses: [...] }",
				Code: "matcher.profile_shape", Line: n.Line, Column: n.Column,
			})
			return p, false
		}
		if !hasClauses && hasName {
			bag.Add(Issue{
				Path: path, Message: "use a list of clauses, or include 'clauses' with legacy form",
				Code: "matcher.legacy_incomplete", Line: n.Line, Column: n.Column,
			})
			return p, false
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if !matcherProfileKeys[k.Value] {
				bag.Add(Issue{
					Path: path + "." + k.Value, Message: "unknown key", Code: "matcher.unknown_key",
					Line: k.Line, Column: k.Column, Received: k.Value,
				})
				continue
			}
			switch k.Value {
			case "name":
				if v.Kind == yaml.ScalarNode {
					p.Name = v.Value
				}
			case "clauses":
				p.Clauses = decodeClauseList(v, path+".clauses", bag)
			}
		}
		if len(p.Clauses) == 0 {
			bag.Add(Issue{Path: path, Message: "matcher profile must contain at least one clause", Code: "matcher.empty"})
		}
		if strings.TrimSpace(p.Name) != "" && !isProfileName(strings.TrimSpace(p.Name)) {
			bag.Add(Issue{
				Path: path + ".name", Message: "name must match ^[A-Za-z_][A-Za-z0-9_]*$",
				Code: "matcher.profile_name", Received: p.Name, ReceivedKind: "string",
			})
		}
		return p, true
	default:
		bag.Add(Issue{
			Path: path, Message: "must be a list of clauses or a legacy object", Code: "matcher.profile_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return p, false
	}
}

func decodeClauseList(n *yaml.Node, path string, bag *IssueBag) []map[string]any {
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{
			Path: path, Message: "must be a list of clause objects", Code: "matcher.clauses_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	out := make([]map[string]any, 0, len(n.Content))
	for i, c := range n.Content {
		cp := fmt.Sprintf("%s[%d]", path, i)
		m, ok := decodeClauseMap(c, cp, bag)
		if ok {
			out = append(out, m)
		}
	}
	return out
}

func decodeClauseMap(n *yaml.Node, path string, bag *IssueBag) (map[string]any, bool) {
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be an object", Code: "matcher.clause_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil, false
	}
	if len(n.Content) != 2 {
		bag.Add(Issue{
			Path: path, Message: "must have exactly one clause key", Code: "matcher.clause_keys",
			Line: n.Line, Column: n.Column,
		})
		// still try to decode for accumulation
	}
	out := map[string]any{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		out[k.Value] = yamlNodeToAny(v)
	}
	validateMatcherClause(out, path, bag)
	return out, true
}

func yamlNodeToAny(n *yaml.Node) any {
	switch n.Kind {
	case yaml.ScalarNode:
		switch n.Tag {
		case "!!bool":
			return n.Value == "true" || n.Value == "True"
		case "!!int":
			if i, err := strconv.Atoi(n.Value); err == nil {
				return i
			}
			return n.Value
		case "!!null":
			return nil
		default:
			return n.Value
		}
	case yaml.SequenceNode:
		xs := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			xs = append(xs, yamlNodeToAny(c))
		}
		return xs
	case yaml.MappingNode:
		m := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			m[n.Content[i].Value] = yamlNodeToAny(n.Content[i+1])
		}
		return m
	default:
		return nil
	}
}

func validateMatcherClause(item map[string]any, path string, bag *IssueBag) {
	if len(item) != 1 {
		bag.Add(Issue{Path: path, Message: "must have exactly one clause key", Code: "matcher.clause_keys"})
		if len(item) == 0 {
			return
		}
	}
	var key string
	var val any
	for k, v := range item {
		key, val = k, v
		break
	}
	if !matcherClauseKeys[key] {
		bag.Add(Issue{
			Path: path, Message: fmt.Sprintf("unknown clause type %q", key),
			Code: "matcher.unknown_clause", Received: key, ReceivedKind: "string",
		})
		return
	}
	switch key {
	case "host", "path", "query", "method", "status", "expression", "remote_ip", "client_ip":
		s, ok := val.(string)
		if !ok || strings.TrimSpace(s) == "" {
			bag.Add(Issue{
				Path: path + "." + key, Message: "must be a non-empty string",
				Code: "matcher.clause_string", ReceivedKind: fmt.Sprintf("%T", val),
			})
		}
	case "protocol":
		s, _ := val.(string)
		if s != "http" && s != "https" && s != "grpc" {
			bag.Add(Issue{
				Path: path + ".protocol", Message: "must be http, https, or grpc",
				Code: "matcher.protocol", Received: fmt.Sprint(val), ReceivedKind: fmt.Sprintf("%T", val),
			})
		}
	case "path_regexp", "header", "vars", "vars_regexp":
		m, ok := val.(map[string]any)
		if !ok || len(m) == 0 {
			bag.Add(Issue{
				Path: path + "." + key, Message: "must be a non-empty object",
				Code: "matcher.clause_object", ReceivedKind: fmt.Sprintf("%T", val),
			})
			return
		}
		for nk, nv := range m {
			if strings.TrimSpace(nk) == "" {
				bag.Add(Issue{Path: path + "." + key, Message: "keys must be non-empty strings", Code: "matcher.clause_key"})
			}
			if key != "header" {
				if s, ok := nv.(string); !ok || strings.TrimSpace(s) == "" {
					bag.Add(Issue{
						Path: fmt.Sprintf("%s.%s.%s", path, key, nk), Message: "pattern/value must be a non-empty string",
						Code: "matcher.clause_value", ReceivedKind: fmt.Sprintf("%T", nv),
					})
				}
			} else if _, ok := nv.(string); !ok {
				bag.Add(Issue{
					Path: fmt.Sprintf("%s.header.%s", path, nk), Message: "value must be a string",
					Code: "matcher.header_value", ReceivedKind: fmt.Sprintf("%T", nv),
				})
			}
		}
	case "header_regexp":
		m, ok := val.(map[string]any)
		if !ok || len(m) == 0 {
			bag.Add(Issue{Path: path + ".header_regexp", Message: "must be a non-empty object", Code: "matcher.clause_object"})
			return
		}
		for nk, nv := range m {
			arr, ok := nv.([]any)
			if !ok || len(arr) != 2 {
				bag.Add(Issue{
					Path:    fmt.Sprintf("%s.header_regexp.%s", path, nk),
					Message: "value must be [field, pattern] (two strings)", Code: "matcher.header_regexp",
				})
				continue
			}
			for _, x := range arr {
				s, ok := x.(string)
				if !ok || strings.TrimSpace(s) == "" {
					bag.Add(Issue{
						Path:    fmt.Sprintf("%s.header_regexp.%s", path, nk),
						Message: "field and pattern must be non-empty strings", Code: "matcher.header_regexp",
					})
				}
			}
		}
	case "file":
		m, ok := val.(map[string]any)
		if !ok {
			bag.Add(Issue{Path: path + ".file", Message: "must be an object with try_files", Code: "matcher.file"})
			return
		}
		tf, ok := m["try_files"]
		arr, ok2 := tf.([]any)
		if !ok || !ok2 || len(arr) == 0 {
			bag.Add(Issue{Path: path + ".file.try_files", Message: "must be a non-empty list of strings", Code: "matcher.file_try"})
		} else {
			for i, t := range arr {
				s, ok := t.(string)
				if !ok || strings.TrimSpace(s) == "" {
					bag.Add(Issue{
						Path: fmt.Sprintf("%s.file.try_files[%d]", path, i), Message: "must be a non-empty string",
						Code: "matcher.file_try_item",
					})
				}
			}
		}
		for k := range m {
			if k != "try_files" {
				bag.Add(Issue{Path: path + ".file." + k, Message: "unknown key", Code: "matcher.file_unknown", Received: k})
			}
		}
	case "not":
		arr, ok := val.([]any)
		if !ok {
			bag.Add(Issue{Path: path + ".not", Message: "must be a list of clause objects", Code: "matcher.not"})
			return
		}
		for i, sub := range arr {
			sm, ok := sub.(map[string]any)
			if !ok {
				bag.Add(Issue{
					Path: fmt.Sprintf("%s.not[%d]", path, i), Message: "must be an object", Code: "matcher.clause_kind",
				})
				continue
			}
			validateMatcherClause(sm, fmt.Sprintf("%s.not[%d]", path, i), bag)
		}
	}
}

func validateMatchers(doc *Document, bag *IssueBag) {
	for name, m := range doc.Matchers {
		_ = name
		_ = m
		// clause validation already ran at decode; empty already flagged
	}
}
