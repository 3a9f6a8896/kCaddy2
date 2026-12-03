package caddyconfig

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func decodeReverseProxyMap(n *yaml.Node, bag *IssueBag) map[string]ReverseProxy {
	out := map[string]ReverseProxy{}
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "null") {
		return out
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "helpers.reverse_proxy", Message: "must be a mapping", Code: "rpx.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		nameNode, valNode := n.Content[i], n.Content[i+1]
		name := nameNode.Value
		path := "helpers.reverse_proxy." + name
		if !isProfileName(name) {
			bag.Add(Issue{
				Path: path, Message: "profile key must match ^[A-Za-z_][A-Za-z0-9_]*$",
				Code: "matcher.profile_name", Received: name, ReceivedKind: "string",
				Line: nameNode.Line, Column: nameNode.Column,
			})
		}
		prof, ok := decodeReverseProxy(valNode, path, bag)
		if ok {
			out[name] = prof
		}
	}
	return out
}

var reverseProxyProfileKeys = map[string]bool{
	"matcher": true, "uri": true, "transport": true, "header_up": true, "header_down": true,
	"custom_config": true, "matchers_templates": true, "handle_response": true,
}

func decodeReverseProxy(n *yaml.Node, path string, bag *IssueBag) (ReverseProxy, bool) {
	var p ReverseProxy
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "rpx.profile_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return p, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !reverseProxyProfileKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "rpx.unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "matcher":
			if v.Kind == yaml.ScalarNode {
				p.Matcher = v.Value
			}
		case "uri":
			if v.Kind == yaml.ScalarNode {
				p.URI = v.Value
			} else {
				bag.Add(Issue{
					Path: path + ".uri", Message: "must be a non-empty string", Code: "rpx.uri",
					Line: v.Line, Column: v.Column, ReceivedKind: kindName(v),
				})
			}
		case "custom_config":
			if v.Kind == yaml.ScalarNode {
				p.CustomConfig = v.Value
			}
		case "transport":
			t := decodeTransport(v, path+".transport", bag)
			p.Transport = &t
		case "header_up":
			h := decodeHeaderSetStrip(v, path+".header_up", bag)
			p.HeaderUp = &h
		case "header_down":
			h := decodeHeaderSetStrip(v, path+".header_down", bag)
			p.HeaderDown = &h
		case "matchers_templates":
			p.MatchersTemplates = decodeMatchersTemplatesValue(v, path+".matchers_templates", bag)
		case "handle_response":
			p.HandleResponse = decodeHandleResponse(v, path+".handle_response", bag)
		}
	}
	if strings.TrimSpace(p.URI) == "" {
		bag.Add(Issue{Path: path + ".uri", Message: "uri must be a non-empty string", Code: "rpx.uri"})
	}
	ValidateMatchersTemplates(p.MatchersTemplates, path+".matchers_templates", bag)
	return p, true
}

var reverseProxyTransportKeys = map[string]bool{
	"mode": true, "tls_insecure_skip_verify": true, "tls_server_name": true, "custom_config": true,
}

func decodeTransport(n *yaml.Node, path string, bag *IssueBag) ReverseProxyTransport {
	t := ReverseProxyTransport{Mode: "http"}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "rpx.transport_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return t
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !reverseProxyTransportKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "rpx.transport_unknown",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "mode":
			if v.Kind == yaml.ScalarNode {
				t.Mode = v.Value
			}
		case "tls_server_name":
			if v.Kind == yaml.ScalarNode {
				t.TLSServerName = v.Value
			}
		case "custom_config":
			if v.Kind == yaml.ScalarNode {
				t.CustomConfig = v.Value
			}
		case "tls_insecure_skip_verify":
			if v.Kind == yaml.ScalarNode {
				b := v.Value == "true" || v.Value == "True"
				t.TLSInsecureSkipVerify = &b
			}
		}
	}
	if t.Mode != "" && t.Mode != "http" {
		bag.Add(Issue{
			Path: path + ".mode", Message: "mode must be 'http'", Code: "rpx.transport_mode",
			Received: t.Mode, ReceivedKind: "string",
		})
	}
	return t
}

var headerSetStripKeys = map[string]bool{"set": true, "strip": true}

func decodeHeaderSetStrip(n *yaml.Node, path string, bag *IssueBag) HeaderSetStrip {
	var h HeaderSetStrip
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "rpx.header_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return h
	}
	saw := false
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !headerSetStripKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "rpx.header_unknown",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		saw = true
		switch k.Value {
		case "set":
			h.Set = decodeStringList(v, path+".set", bag)
		case "strip":
			h.Strip = decodeStringList(v, path+".strip", bag)
		}
	}
	if !saw || (len(h.Set) == 0 && len(h.Strip) == 0) {
		bag.Add(Issue{Path: path, Message: "must define at least one of 'set' or 'strip'", Code: "rpx.header_empty"})
	}
	for i, item := range h.Set {
		if !isHeaderKV(item) {
			bag.Add(Issue{
				Path: fmt.Sprintf("%s.set[%d]", path, i), Message: "must be a string 'Name: value' (colon-space)",
				Code: "headers.set_kv", Received: item, ReceivedKind: "string",
			})
		}
	}
	for i, item := range h.Strip {
		if strings.TrimSpace(item) == "" {
			bag.Add(Issue{
				Path: fmt.Sprintf("%s.strip[%d]", path, i), Message: "must be a non-empty string",
				Code: "headers.strip_empty", Received: item, ReceivedKind: "string",
			})
		}
	}
	return h
}

func decodeMatchersTemplatesValue(n *yaml.Node, path string, bag *IssueBag) any {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return nil
		}
		return n.Value
	case yaml.SequenceNode:
		return decodeStringList(n, path, bag)
	default:
		bag.Add(Issue{
			Path: path, Message: "must be a string or list of strings", Code: "matchers.templates_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
}

func decodeHandleResponse(n *yaml.Node, path string, bag *IssueBag) []HandleResponseDef {
	nodes := []*yaml.Node{}
	switch n.Kind {
	case yaml.MappingNode:
		nodes = []*yaml.Node{n}
	case yaml.SequenceNode:
		nodes = n.Content
	default:
		bag.Add(Issue{
			Path: path, Message: "must be an object or list of objects", Code: "rpx.hr_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	out := make([]HandleResponseDef, 0, len(nodes))
	for i, c := range nodes {
		cp := path
		if n.Kind == yaml.SequenceNode {
			cp = fmt.Sprintf("%s[%d]", path, i)
		}
		hr, ok := decodeOneHandleResponse(c, cp, bag)
		if ok {
			out = append(out, hr)
		}
	}
	return out
}

var handleResponseKeys = map[string]bool{"matcher": true, "error": true}

func decodeOneHandleResponse(n *yaml.Node, path string, bag *IssueBag) (HandleResponseDef, bool) {
	var hr HandleResponseDef
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "rpx.hr_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return hr, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !handleResponseKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "rpx.hr_unknown",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "matcher":
			if v.Kind == yaml.ScalarNode {
				hr.Matcher = v.Value
			}
		case "error":
			hr.Error = decodeHandleResponseError(v, path+".error", bag)
		}
	}
	if strings.TrimSpace(hr.Matcher) == "" {
		bag.Add(Issue{Path: path + ".matcher", Message: "handle_response.matcher must be a non-empty string", Code: "rpx.hr_matcher"})
	}
	if !hr.Error.Set {
		bag.Add(Issue{Path: path + ".error", Message: "handle_response.error is required", Code: "rpx.hr_error"})
	}
	return hr, true
}

var handleResponseErrorKeys = map[string]bool{"message": true, "status": true}

func decodeHandleResponseError(n *yaml.Node, path string, bag *IssueBag) HandleResponseError {
	var e HandleResponseError
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "rpx.hr_error_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return e
	}
	e.Set = true
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !handleResponseErrorKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "rpx.hr_error_unknown",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "message":
			if v.Kind == yaml.ScalarNode {
				e.Message = v.Value
			}
		case "status":
			if v.Kind == yaml.ScalarNode {
				st, err := strconv.Atoi(v.Value)
				if err != nil {
					bag.Add(Issue{
						Path: path + ".status", Message: "error.status must be 100-599", Code: "rpx.hr_status",
						Received: v.Value, ReceivedKind: kindName(v), Line: v.Line, Column: v.Column,
					})
				} else {
					e.Status = st
				}
			}
		}
	}
	if e.Status < 100 || e.Status > 599 {
		bag.Add(Issue{
			Path: path + ".status", Message: "error.status must be 100-599", Code: "rpx.hr_status",
			Received: strconv.Itoa(e.Status), ReceivedKind: "int",
		})
	}
	return e
}

func validateReverseProxies(doc *Document, bag *IssueBag) {
	_ = doc
	_ = bag
	// field validation done at decode
}
