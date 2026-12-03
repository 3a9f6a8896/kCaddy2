package yamledit

import (
	"os"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// zeroPos clears Line/Column so issue lists can be compared across a re-emit:
// Emit does not preserve blank lines, so positions shift (documented loss).
func zeroPos(in []caddyconfig.Issue) []caddyconfig.Issue {
	out := make([]caddyconfig.Issue, len(in))
	for i, iss := range in {
		iss.Line, iss.Column = 0, 0
		out[i] = iss
	}
	return out
}

func TestRoundTrip(t *testing.T) {
	for _, path := range []string{
		"../../../testing/e2e/edge/fixtures/generated/kcaddy.edge.yaml",
		"../../../config/kcaddy.yaml.example",
	} {
		path := path
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile(path)
			require.NoError(t, err)

			root, err := Parse(data)
			require.NoError(t, err)
			out, err := Emit(root)
			require.NoError(t, err)

			wantDoc, wantIssues := caddyconfig.Decode(data)
			gotDoc, gotIssues := caddyconfig.Decode(out)

			assert.Equal(t, wantDoc, gotDoc, "decoded Document must be unchanged by round trip")
			assert.Equal(t, zeroPos(wantIssues), zeroPos(gotIssues), "issue list must be unchanged (positions aside)")
		})
	}
}

func TestParseRejects(t *testing.T) {
	_, err := Parse([]byte("- a\n- b\n")) // sequence root
	assert.ErrorIs(t, err, ErrNotMapping)

	_, err = Parse([]byte("a: 1\n---\nb: 2\n")) // two documents
	assert.ErrorIs(t, err, ErrNotMapping)

	_, err = Parse(nil) // empty
	assert.ErrorIs(t, err, ErrNotMapping)

	_, err = Parse([]byte("a: 1\nb: 2\n"))
	assert.NoError(t, err)
}
