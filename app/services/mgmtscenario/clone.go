package mgmtscenario

import (
	"bytes"
	"encoding/gob"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

func init() {
	gob.Register(map[string]any{})
	gob.Register([]any{})
	gob.Register([]map[string]any{})
	gob.Register([]string{})
}

func emptyDocument() *caddyconfig.Document {
	return &caddyconfig.Document{
		Headers:        map[string]caddyconfig.HeaderProfile{},
		Filters:        map[string]caddyconfig.FilterProfile{},
		Matchers:       map[string]caddyconfig.MatcherProfile{},
		ReverseProxies: map[string]caddyconfig.ReverseProxy{},
	}
}

func cloneDocument(src *caddyconfig.Document) *caddyconfig.Document {
	dst := emptyDocument()
	if src == nil {
		return dst
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(src); err != nil {
		return cloneDocumentManual(src)
	}
	var out caddyconfig.Document
	if err := gob.NewDecoder(&buf).Decode(&out); err != nil {
		return cloneDocumentManual(src)
	}
	ensureMaps(&out)
	return &out
}

func ensureMaps(doc *caddyconfig.Document) {
	if doc.Headers == nil {
		doc.Headers = map[string]caddyconfig.HeaderProfile{}
	}
	if doc.Filters == nil {
		doc.Filters = map[string]caddyconfig.FilterProfile{}
	}
	if doc.Matchers == nil {
		doc.Matchers = map[string]caddyconfig.MatcherProfile{}
	}
	if doc.ReverseProxies == nil {
		doc.ReverseProxies = map[string]caddyconfig.ReverseProxy{}
	}
}

func cloneDocumentManual(src *caddyconfig.Document) *caddyconfig.Document {
	dst := emptyDocument()
	if src.ForceRebuild != nil {
		v := *src.ForceRebuild
		dst.ForceRebuild = &v
	}
	if src.Paths != nil {
		p := *src.Paths
		dst.Paths = &p
	}
	if src.Coraza != nil {
		c := *src.Coraza
		dst.Coraza = &c
	}
	if src.Fingerprints != nil {
		f := *src.Fingerprints
		dst.Fingerprints = &f
	}
	if src.Honeypot != nil {
		h := *src.Honeypot
		h.Sites = append([]string(nil), src.Honeypot.Sites...)
		dst.Honeypot = &h
	}
	for k, h := range src.Headers {
		dst.Headers[k] = cloneHeader(h)
	}
	for k, f := range src.Filters {
		dst.Filters[k] = cloneFilter(f)
	}
	for k, m := range src.Matchers {
		dst.Matchers[k] = cloneMatcher(m)
	}
	for k, r := range src.ReverseProxies {
		dst.ReverseProxies[k] = r
	}
	dst.Caddyfile = src.Caddyfile
	dst.Sites = append([]caddyconfig.SiteConfig(nil), src.Sites...)
	return dst
}

func cloneHeader(h caddyconfig.HeaderProfile) caddyconfig.HeaderProfile {
	out := caddyconfig.HeaderProfile{
		Set:   append([]string(nil), h.Set...),
		Strip: append([]string(nil), h.Strip...),
	}
	if h.Defer != nil {
		v := *h.Defer
		out.Defer = &v
	}
	return out
}

func cloneFilter(f caddyconfig.FilterProfile) caddyconfig.FilterProfile {
	out := f
	out.List = append([]string(nil), f.List...)
	return out
}

func cloneMatcher(m caddyconfig.MatcherProfile) caddyconfig.MatcherProfile {
	out := m
	if m.Clauses == nil {
		return out
	}
	cloned := cloneAny(m.Clauses)
	if clauses, ok := cloned.([]map[string]any); ok {
		out.Clauses = clauses
	}
	return out
}

func cloneAny(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case []string:
		return append([]string(nil), t...)
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = cloneAny(t[i])
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(t))
		for i := range t {
			out[i] = cloneStringMap(t[i])
		}
		return out
	case map[string]any:
		return cloneStringMap(t)
	default:
		return t
	}
}

func cloneStringMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneAny(v)
	}
	return out
}
