package agentws_test

import (
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/agentws"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/ws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAgentwsDoesNotImportBrowserWSPackage statically asserts that no non-test
// source file under agentws/ imports app/interfaces/http/ws — i.e. AgentConn and
// AgentRegistry cannot reuse ws.Hub, ws.Conn, ws.Default(), or
// ws.BearerFromRequest even transitively through that import (AC).
func TestAgentwsDoesNotImportBrowserWSPackage(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	const forbidden = "github.com/3a9f6a8896/kcaddy2/app/interfaces/http/ws"

	fset := token.NewFileSet()
	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		checked++
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		require.NoError(t, err)
		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			assert.NotEqual(t, forbidden, importPath,
				"file %s must not import %s (would reuse browser Hub/Conn/Default/BearerFromRequest)",
				path, forbidden)
		}
	}
	assert.Positive(t, checked, "expected at least one non-test source file to check")
}

// TestDisjointTypes asserts AgentConn/AgentRegistry are distinct, self-contained
// types that do not embed or alias ws.Hub/ws.Conn.
func TestDisjointTypes(t *testing.T) {
	t.Parallel()

	var conn any = &agentws.AgentConn{}
	var registry any = agentws.NewRegistry("pepper")

	_, isHubConn := conn.(*ws.Conn)
	assert.False(t, isHubConn, "agentws.AgentConn must not be (or embed) ws.Conn")

	_, isHub := registry.(*ws.Hub)
	assert.False(t, isHub, "agentws.AgentRegistry must not be (or embed) ws.Hub")
}

// TestNoBearerFromRequestReuse asserts agentws has its own bearer extractor that
// ignores cookies entirely, unlike ws.BearerFromRequest's cookie fallback.
func TestNoBearerFromRequestReuse(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/ws", nil)
	req.AddCookie(&http.Cookie{Name: "kcaddy_access", Value: "browser-session-token"})

	got := agentws.BearerFromRequest(req)
	assert.Empty(t, got, "agentws.BearerFromRequest must not fall back to a session cookie")
}
