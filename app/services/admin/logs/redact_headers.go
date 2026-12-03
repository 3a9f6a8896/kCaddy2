package logs

import (
	"net/url"
	"strings"
)

var sensitiveHeaderNames = map[string]struct{}{
	"authorization":          {},
	"cookie":                 {},
	"sec-websocket-protocol": {},
	"proxy-authorization":    {},
	"x-api-key":              {},
}

// RedactHeaders returns a copy of headers safe for weblog request_params.
func RedactHeaders(headers map[string]string) map[string]interface{} {
	if len(headers) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(headers))
	for k, v := range headers {
		if isSensitiveHeader(k) || strings.Contains(strings.ToLower(v), "bearer ") {
			out[k] = "[redacted]"
			continue
		}
		out[k] = v
	}
	return out
}

func isSensitiveHeader(name string) bool {
	_, ok := sensitiveHeaderNames[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// QueryParamsFromPath parses the query string from a path+query weblog path.
func QueryParamsFromPath(path string) map[string]interface{} {
	idx := strings.Index(path, "?")
	if idx < 0 {
		return nil
	}
	vals, err := url.ParseQuery(path[idx+1:])
	if err != nil || len(vals) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(vals))
	for k, v := range vals {
		if len(v) == 1 {
			out[k] = v[0]
		} else {
			out[k] = v
		}
	}
	return out
}

// BuildRequestParams merges query params and safe headers for detail view.
func BuildRequestParams(path string, headers map[string]string) map[string]interface{} {
	params := QueryParamsFromPath(path)
	safeHeaders := RedactHeaders(headers)
	if params == nil && safeHeaders == nil {
		return nil
	}
	out := make(map[string]interface{})
	for k, v := range params {
		out[k] = v
	}
	for k, v := range safeHeaders {
		out["header:"+k] = v
	}
	return out
}
