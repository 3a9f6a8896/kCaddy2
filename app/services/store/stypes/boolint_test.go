package stypes_test

import (
	"database/sql/driver"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoolInt_ValueEncodesInt64(t *testing.T) {
	v, err := stypes.BoolInt(true).Value()
	require.NoError(t, err)
	assert.Equal(t, int64(1), v)

	v, err = stypes.BoolInt(false).Value()
	require.NoError(t, err)
	assert.Equal(t, int64(0), v)

	// Regression: pgx cannot encode plain bool into int4 — Valuer must not return bool.
	_, ok := v.(bool)
	assert.False(t, ok, "BoolInt.Value must not return Go bool (pgx int4 encode fails)")
	_, ok = v.(int64)
	assert.True(t, ok)
}

func TestBoolInt_ScanFromInt(t *testing.T) {
	var b stypes.BoolInt
	require.NoError(t, b.Scan(int64(1)))
	assert.Equal(t, stypes.BoolInt(true), b)
	require.NoError(t, b.Scan(int64(0)))
	assert.Equal(t, stypes.BoolInt(false), b)
}

func TestNullBoolInt_Value(t *testing.T) {
	v, err := (stypes.NullBoolInt{}).Value()
	require.NoError(t, err)
	assert.Nil(t, v)

	v, err = (stypes.NullBoolInt{Bool: true, Valid: true}).Value()
	require.NoError(t, err)
	assert.Equal(t, driver.Value(int64(1)), v)
}

func TestNullRawJSON_ScanStringAndBytes(t *testing.T) {
	var n stypes.NullRawJSON
	require.NoError(t, n.Scan(`{"a":"b"}`))
	assert.True(t, n.Valid)
	assert.JSONEq(t, `{"a":"b"}`, string(n.RawMessage))

	require.NoError(t, n.Scan([]byte(`{"x":1}`)))
	assert.True(t, n.Valid)
	assert.JSONEq(t, `{"x":1}`, string(n.RawMessage))

	require.NoError(t, n.Scan(nil))
	assert.False(t, n.Valid)

	v, err := (stypes.NullRawJSON{RawMessage: []byte(`{"ok":true}`), Valid: true}).Value()
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, v)
	_, isBool := v.(bool)
	assert.False(t, isBool)
}
