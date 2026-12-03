package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
)

// mgmtReq builds a request with the loopback Host/Origin policy required by mgmt CSRF guard (R11/P11).
func mgmtReq(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Host = "127.0.0.1:7770"
	return req
}
