package caddyconfig

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// rootKeys lists the top-level keys Decode accepts. It mirrors the switch in
// Decode, which stays the decoder; TestRootAndHelpersKeysMatchSwitch binds them.
var rootKeys = map[string]bool{
	"paths": true, "helpers": true, "force_rebuild": true, "coraza": true,
	"fingerprints": true, "honeypot": true, "Caddyfile": true, "sites": true,
}

// helpersKeys lists the keys decodeHelpers accepts under helpers. It mirrors
// the switch in decodeHelpers.
var helpersKeys = map[string]bool{
	"headers": true, "filters": true, "matchers": true, "reverse_proxy": true,
}

// Decode parses redirector YAML bytes into a Document and collects decode Issues
// (unknown keys inside the validated slice, type errors). Line/column come from
// yaml.Node positions when available.
func Decode(data []byte) (*Document, []Issue) {
	var bag IssueBag
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		bag.Add(Issue{
			Path:     "<root>",
			Message:  "invalid YAML: " + err.Error(),
			Code:     "yaml.parse",
			Severity: SeverityError,
		})
		return nil, bag.Items()
	}
	docNode := &root
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		docNode = root.Content[0]
	}
	if docNode.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path:     "<root>",
			Message:  "document must be a mapping",
			Code:     "yaml.root_kind",
			Line:     docNode.Line,
			Column:   docNode.Column,
			Severity: SeverityError,
		})
		return nil, bag.Items()
	}

	doc := &Document{
		Headers:        map[string]HeaderProfile{},
		Filters:        map[string]FilterProfile{},
		Matchers:       map[string]MatcherProfile{},
		ReverseProxies: map[string]ReverseProxy{},
	}

	for i := 0; i+1 < len(docNode.Content); i += 2 {
		keyNode := docNode.Content[i]
		valNode := docNode.Content[i+1]
		switch keyNode.Value {
		case "paths":
			doc.Paths = decodePaths(valNode, &bag)
		case "helpers":
			decodeHelpers(valNode, doc, &bag)
		case "force_rebuild":
			doc.ForceRebuild = decodeBoolPtr(valNode, "force_rebuild", &bag)
		case "coraza":
			doc.Coraza = decodeCoraza(valNode, &bag)
		case "fingerprints":
			doc.Fingerprints = decodeFingerprints(valNode, &bag)
		case "honeypot":
			doc.Honeypot = decodeHoneypot(valNode, &bag)
		case "Caddyfile":
			cf := decodeCaddyfile(valNode, &bag)
			doc.Caddyfile = &cf
		case "sites":
			doc.Sites = decodeSites(valNode, &bag)
		default:
			bag.Add(Issue{
				Path: keyNode.Value, Message: "unknown key", Code: "root.unknown_key",
				Line: keyNode.Line, Column: keyNode.Column, Received: keyNode.Value, ReceivedKind: "string",
			})
		}
	}
	if doc.Coraza == nil {
		cfg := DefaultCorazaConfig()
		doc.Coraza = &cfg
	}
	if doc.Fingerprints == nil {
		cfg := DefaultFingerprintsConfig()
		doc.Fingerprints = &cfg
	}
	if doc.Honeypot == nil {
		cfg := DefaultHoneypotConfig()
		doc.Honeypot = &cfg
	}
	return doc, bag.Items()
}

var pathsKeys = map[string]bool{
	"root": true, "config_dir": true, "www": true, "log": true, "storage": true, "assets": true,
}

func decodePaths(n *yaml.Node, bag *IssueBag) *PathsConfig {
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "" || n.Value == "null") {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "paths", Message: "must be a mapping", Code: "paths.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	p := &PathsConfig{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !pathsKeys[k.Value] {
			bag.Add(Issue{
				Path: "paths." + k.Value, Message: "unknown key", Code: "paths.unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value, ReceivedKind: "string",
			})
			continue
		}
		if v.Kind != yaml.ScalarNode {
			bag.Add(Issue{
				Path: "paths." + k.Value, Message: "must be a string", Code: "paths.type",
				Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
			})
			continue
		}
		switch k.Value {
		case "root":
			p.Root = v.Value
		case "config_dir":
			p.ConfigDir = v.Value
		case "www":
			p.WWW = v.Value
		case "log":
			p.Log = v.Value
		case "storage":
			p.Storage = v.Value
		case "assets":
			p.Assets = v.Value
		}
	}
	return p
}

func decodeHelpers(n *yaml.Node, doc *Document, bag *IssueBag) {
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "helpers", Message: "must be a mapping", Code: "helpers.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		switch k.Value {
		case "headers":
			doc.Headers = decodeHeaderMap(v, bag)
		case "filters":
			doc.Filters = decodeFilterMap(v, bag)
		case "matchers":
			doc.Matchers = decodeMatchersMap(v, bag)
		case "reverse_proxy":
			doc.ReverseProxies = decodeReverseProxyMap(v, bag)
		default:
			bag.Add(Issue{
				Path: "helpers." + k.Value, Message: "unknown key", Code: "helpers.unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value, ReceivedKind: "string",
			})
		}
	}
}

func decodeHeaderMap(n *yaml.Node, bag *IssueBag) map[string]HeaderProfile {
	out := map[string]HeaderProfile{}
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "null") {
		return out
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "helpers.headers", Message: "must be a mapping", Code: "headers.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		nameNode, valNode := n.Content[i], n.Content[i+1]
		name := nameNode.Value
		path := "helpers.headers." + name
		prof, ok := decodeHeaderProfile(valNode, path, bag)
		if ok {
			out[name] = prof
		}
	}
	return out
}

var headerProfileKeys = map[string]bool{"set": true, "strip": true, "defer": true}

func decodeHeaderProfile(n *yaml.Node, path string, bag *IssueBag) (HeaderProfile, bool) {
	var p HeaderProfile
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "headers.profile_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return p, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !headerProfileKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "headers.unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "set":
			p.Set = decodeStringList(v, path+".set", bag)
		case "strip":
			p.Strip = decodeStringList(v, path+".strip", bag)
		case "defer":
			if v.Kind != yaml.ScalarNode {
				bag.Add(Issue{
					Path: path + ".defer", Message: "must be a boolean", Code: "headers.defer_type",
					Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
				})
				continue
			}
			b := v.Value == "true" || v.Value == "True" || v.Value == "yes"
			p.Defer = &b
		}
	}
	return p, true
}

func decodeFilterMap(n *yaml.Node, bag *IssueBag) map[string]FilterProfile {
	out := map[string]FilterProfile{}
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "null") {
		return out
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "helpers.filters", Message: "must be a mapping", Code: "filters.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		nameNode, valNode := n.Content[i], n.Content[i+1]
		name := nameNode.Value
		path := "helpers.filters." + name
		prof, ok := decodeFilterProfile(valNode, path, bag)
		if ok {
			out[name] = prof
		}
	}
	return out
}

var filterProfileKeys = map[string]bool{"type": true, "kind": true, "list": true, "list_file": true, "source": true}

func decodeFilterProfile(n *yaml.Node, path string, bag *IssueBag) (FilterProfile, bool) {
	var p FilterProfile
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "filters.profile_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return p, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !filterProfileKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "filters.unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "type":
			if v.Kind == yaml.ScalarNode {
				p.Type = v.Value
			}
		case "kind":
			if v.Kind == yaml.ScalarNode {
				p.Kind = v.Value
			}
		case "list":
			p.List = decodeStringList(v, path+".list", bag)
		case "list_file":
			if v.Kind == yaml.ScalarNode {
				p.ListFile = v.Value
			}
		case "source":
			switch v.Kind {
			case yaml.ScalarNode:
				p.Source = v.Value
			case yaml.SequenceNode:
				var xs []string
				for _, c := range v.Content {
					if c.Kind == yaml.ScalarNode {
						xs = append(xs, c.Value)
					}
				}
				p.Source = xs
			default:
				bag.Add(Issue{
					Path: path + ".source", Message: "must be a string or list of strings",
					Code: "filters.source_type", Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
				})
			}
		}
	}
	return p, true
}

func decodeStringList(n *yaml.Node, path string, bag *IssueBag) []string {
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{
			Path: path, Message: "must be a list of strings", Code: "list.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	out := make([]string, 0, len(n.Content))
	for i, c := range n.Content {
		if c.Kind != yaml.ScalarNode {
			bag.Add(Issue{
				Path: fmt.Sprintf("%s[%d]", path, i), Message: "must be a string",
				Code: "list.item_type", Line: c.Line, Column: c.Column, ReceivedKind: kindName(c),
			})
			continue
		}
		out = append(out, c.Value)
	}
	return out
}

func kindName(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "object"
	case yaml.SequenceNode:
		return "array"
	case yaml.ScalarNode:
		return "string"
	default:
		return "unknown"
	}
}

// DecodeAndValidate decodes then validates, merging all Issues.
func DecodeAndValidate(data []byte) (*Document, []Issue) {
	doc, decIssues := Decode(data)
	var bag IssueBag
	for _, iss := range decIssues {
		bag.Add(iss)
	}
	if doc != nil {
		Validate(doc, &bag)
	}
	return doc, bag.Items()
}
