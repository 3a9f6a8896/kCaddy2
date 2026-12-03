package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"syscall"
)

func dotenvKeyAllowed(k string) bool {
	return k == "DATABASE_URL" || strings.HasPrefix(k, "KCADDY_")
}

// LoadDotenv loads KEY=VALUE pairs from path into the process env without overriding
// set variables. Missing file is fine. Only KCADDY_* and DATABASE_URL keys are accepted;
// others are skipped with a count-only warning. Errors never include values.
func LoadDotenv(path string, warn func(string)) error {
	f, err := os.Open(path) //nolint:gosec // operator-controlled path
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat %q: %w", path, err)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("refusing to load %q: not owned by current user", path)
	}
	mode := st.Mode().Perm()
	if mode&0o022 != 0 {
		return fmt.Errorf("refusing to load %q: group/other-writable (chmod 600)", path)
	}
	if os.Getenv("KCADDY_ENV") == "production" && mode&0o077 != 0 {
		return fmt.Errorf("refusing to load %q in production: group/other access (chmod 600)", path)
	}

	skipped := 0
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return fmt.Errorf("%s:%d: malformed line (want KEY=VALUE)", path, n)
		}
		if !dotenvKeyAllowed(k) {
			skipped++
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			dq := v[0] == '"'
			v = v[1 : len(v)-1]
			if dq {
				v = unescapeDouble(v)
			}
		}
		if _, set := os.LookupEnv(k); set {
			continue
		}
		if err := os.Setenv(k, v); err != nil {
			return fmt.Errorf("%s:%d: %w", path, n, err)
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read %q: %w", path, err)
	}
	if skipped > 0 && warn != nil {
		warn(fmt.Sprintf("%s: skipped %d key(s) outside KCADDY_*/DATABASE_URL", path, skipped))
	}
	return nil
}

// unescapeDouble resolves \n, \\ and \" inside a double-quoted value; any other
// backslash sequence stays literal.
func unescapeDouble(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			switch v[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case '\\', '"':
				b.WriteByte(v[i+1])
				i++
				continue
			}
		}
		b.WriteByte(v[i])
	}
	return b.String()
}
