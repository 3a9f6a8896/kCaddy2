package yamledit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFragment_scalarRoundTrip(t *testing.T) {
	val, err := FromValue("foo")
	require.NoError(t, err)

	data, err := Fragment(val, "hello world")
	require.NoError(t, err)

	got, note, err := ParseFragment(data)
	require.NoError(t, err)
	assert.Equal(t, "hello world", note)
	assert.True(t, equalValue(Value(val), Value(got)))
}

func TestFragment_sitesKeepsSitename(t *testing.T) {
	val, err := FromValue(map[string]any{"sitename": "shop", "domains": "shop.example"})
	require.NoError(t, err)

	data, err := Fragment(val, "a site")
	require.NoError(t, err)

	got, note, err := ParseFragment(data)
	require.NoError(t, err)
	assert.Equal(t, "a site", note)
	m, ok := Value(got).(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "shop", m["sitename"])
	assert.True(t, equalValue(Value(val), Value(got)))
}

func TestFragment_emptyNote(t *testing.T) {
	val, err := FromValue(map[string]any{"sitename": "shop"})
	require.NoError(t, err)
	data, err := Fragment(val, "")
	require.NoError(t, err)
	_, note, err := ParseFragment(data)
	require.NoError(t, err)
	assert.Equal(t, "", note)
}
