package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeEnv(t *testing.T, mode os.FileMode, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(p, []byte(body), mode))
	require.NoError(t, os.Chmod(p, mode))
	return p
}

func TestLoadDotenv_parse(t *testing.T) {
	t.Setenv("KCADDY_T_A", "")
	require.NoError(t, os.Unsetenv("KCADDY_T_A"))
	t.Setenv("KCADDY_T_B", "keep")
	t.Setenv("KCADDY_T_Q", "")
	require.NoError(t, os.Unsetenv("KCADDY_T_Q"))
	t.Setenv("OTHER_T", "")
	require.NoError(t, os.Unsetenv("OTHER_T"))
	p := writeEnv(t, 0o600, "# c\n\nKCADDY_T_A=one\nKCADDY_T_B=file\nKCADDY_T_Q=\"q v\"\nOTHER_T=x\nPATH=evil\n")
	var warns []string
	require.NoError(t, LoadDotenv(p, func(m string) { warns = append(warns, m) }))
	assert.Equal(t, "one", os.Getenv("KCADDY_T_A"))
	assert.Equal(t, "keep", os.Getenv("KCADDY_T_B"))
	assert.Equal(t, "q v", os.Getenv("KCADDY_T_Q"))
	assert.Empty(t, os.Getenv("OTHER_T"))
	assert.NotEqual(t, "evil", os.Getenv("PATH"))
	require.Len(t, warns, 1)
	assert.Contains(t, warns[0], "2 key(s)")
	assert.NotContains(t, warns[0], "evil")
}

func TestLoadDotenv_refusals(t *testing.T) {
	tests := []struct {
		name string
		mode os.FileMode
		prod bool
		body string
		ok   bool
	}{
		{"group-writable", 0o660, false, "KCADDY_T_X=1\n", false},
		{"other-writable", 0o602, false, "KCADDY_T_X=1\n", false},
		{"group-readable dev ok", 0o640, false, "KCADDY_T_X=1\n", true},
		{"group-readable prod", 0o640, true, "KCADDY_T_X=1\n", false},
		{"malformed", 0o600, false, "SECRETVALUE\n", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.prod {
				t.Setenv("KCADDY_ENV", "production")
			}
			t.Setenv("KCADDY_T_X", "")
			require.NoError(t, os.Unsetenv("KCADDY_T_X"))
			p := writeEnv(t, tc.mode, tc.body)
			err := LoadDotenv(p, nil)
			if tc.ok {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "SECRETVALUE")
		})
	}
}

func TestLoadDotenv_missing(t *testing.T) {
	require.NoError(t, LoadDotenv(filepath.Join(t.TempDir(), "nope"), nil))
}

func TestLoadDotenv_doubleQuoteEscapes(t *testing.T) {
	pem := "-----BEGIN TEST KEY-----\nZmFrZS10aHJvd2F3YXk=\nZmFrZTI=\n-----END TEST KEY-----\n"
	for _, k := range []string{"KCADDY_T_PEM", "KCADDY_T_SQ", "KCADDY_T_RAW", "KCADDY_T_ESC"} {
		t.Setenv(k, "")
		require.NoError(t, os.Unsetenv(k))
	}
	esc := strings.ReplaceAll(pem, "\n", `\n`)
	body := "KCADDY_T_PEM=\"" + esc + "\"\n" +
		"KCADDY_T_SQ='a\\nb'\n" +
		"KCADDY_T_RAW=a\\nb\n" +
		`KCADDY_T_ESC="q\"x\\y\t"` + "\n"
	require.NoError(t, LoadDotenv(writeEnv(t, 0o600, body), nil))
	assert.Equal(t, pem, os.Getenv("KCADDY_T_PEM"))
	assert.Equal(t, `a\nb`, os.Getenv("KCADDY_T_SQ"))
	assert.Equal(t, `a\nb`, os.Getenv("KCADDY_T_RAW"))
	assert.Equal(t, `q"x\y\t`, os.Getenv("KCADDY_T_ESC"))
}
