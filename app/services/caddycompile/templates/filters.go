package templates

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/flosch/pongo2/v6"
)

func registerFilters() {
	mustFilter("trim", filterTrim)
	mustFilter("indent", filterIndent)
	mustFilter("tojson", filterToJSON)
	mustFilter("startswith", filterStartsWith)
	mustFilter("replace", filterReplace)
	mustFilter("as_list", filterAsList)
}

func mustFilter(name string, fn pongo2.FilterFunction) {
	if err := pongo2.RegisterFilter(name, fn); err != nil {
		// Already registered (e.g. re-init in tests) — replace.
		if err := pongo2.ReplaceFilter(name, fn); err != nil {
			panic(fmt.Sprintf("templates: register filter %q: %v", name, err))
		}
	}
}

func filterTrim(in *pongo2.Value, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	return pongo2.AsValue(strings.TrimSpace(in.String())), nil
}

// filterIndent prefixes each non-empty line with n tabs (Python indent filter parity).
func filterIndent(in *pongo2.Value, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	s := strings.TrimSpace(in.String())
	if s == "" {
		return pongo2.AsValue(""), nil
	}
	n := 1
	if param != nil && param.IsNumber() {
		n = param.Integer()
	}
	if n < 0 {
		n = 0
	}
	prefix := strings.Repeat("\t", n)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return pongo2.AsValue(strings.Join(lines, "\n")), nil
}

func filterToJSON(in *pongo2.Value, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	b, err := json.Marshal(in.Interface())
	if err != nil {
		return nil, &pongo2.Error{Sender: "filter:tojson", OrigError: err}
	}
	return pongo2.AsSafeValue(string(b)), nil
}

func filterStartsWith(in *pongo2.Value, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	return pongo2.AsValue(strings.HasPrefix(in.String(), param.String())), nil
}

func filterReplace(in *pongo2.Value, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	// param format: "old,new" (comma-separated; first comma splits).
	p := param.String()
	old, newv, ok := strings.Cut(p, ",")
	if !ok {
		return nil, &pongo2.Error{
			Sender:    "filter:replace",
			OrigError: fmt.Errorf("expected old,new argument, got %q", p),
		}
	}
	return pongo2.AsValue(strings.ReplaceAll(in.String(), old, newv)), nil
}

func filterAsList(in *pongo2.Value, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	if in.IsNil() {
		return pongo2.AsValue([]any{}), nil
	}
	if in.IsString() {
		s := in.String()
		if s == "" {
			return pongo2.AsValue([]any{}), nil
		}
		return pongo2.AsValue([]any{s}), nil
	}
	v := reflect.ValueOf(in.Interface())
	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]any, v.Len())
		for i := 0; i < v.Len(); i++ {
			out[i] = v.Index(i).Interface()
		}
		return pongo2.AsValue(out), nil
	default:
		return pongo2.AsValue([]any{in.Interface()}), nil
	}
}

// buildSiteAddrs mirrors site.j2 namespace address construction (Jinja namespace → Go).
func buildSiteAddrs(site any, domains any) []string {
	siteMap, _ := asStringMap(site)
	doms := asStringSlice(domains)
	httpOn := truthy(siteMap["http"])
	httpsOn := truthy(siteMap["https"])
	httpPort := intOr(siteMap["http_port"], 80)
	httpsPort := intOr(siteMap["https_port"], 443)

	var addrs []string
	for _, d := range doms {
		if httpOn {
			if httpPort == 80 {
				addrs = append(addrs, "http://"+d)
			} else {
				addrs = append(addrs, fmt.Sprintf("http://%s:%d", d, httpPort))
			}
		}
		if httpsOn {
			if httpsPort == 443 {
				addrs = append(addrs, "https://"+d)
			} else {
				addrs = append(addrs, fmt.Sprintf("https://%s:%d", d, httpsPort))
			}
		}
	}
	return addrs
}

func asStringMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case pongo2.Context:
		return map[string]any(m), true
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Map && rv.Type().Key().Kind() == reflect.String {
			out := make(map[string]any, rv.Len())
			for _, k := range rv.MapKeys() {
				out[k.String()] = rv.MapIndex(k).Interface()
			}
			return out, true
		}
		return map[string]any{}, false
	}
}

func asStringSlice(v any) []string {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]string, 0, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out = append(out, fmt.Sprint(rv.Index(i).Interface()))
		}
		return out
	default:
		return []string{fmt.Sprint(v)}
	}
}

func truthy(v any) bool {
	if v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t != ""
	case int:
		return t != 0
	default:
		return pongo2.AsValue(v).IsTrue()
	}
}

func intOr(v any, def int) int {
	if v == nil {
		return def
	}
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	default:
		return def
	}
}
