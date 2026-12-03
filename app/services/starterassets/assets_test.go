package starterassets_test

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/starterassets"
)

// uaUnsafe mirrors the pattern used by mgmtsignatures.ValidateUA: reject empty,
// control characters, length over 256.
var uaSafe = regexp.MustCompile(`^[\x20-\x7E]+$`)

func TestScannerUAsPassSafetyPattern(t *testing.T) {
	if len(starterassets.ScannerUAs) == 0 {
		t.Fatal("ScannerUAs is empty")
	}
	for _, ua := range starterassets.ScannerUAs {
		if ua == "" || len(ua) > 256 {
			t.Errorf("ua out of bounds: %q", ua)
		}
		if !uaSafe.MatchString(ua) {
			t.Errorf("ua contains unsafe chars: %q", ua)
		}
	}
}

func TestVendorIPsParseAsCIDR(t *testing.T) {
	if len(starterassets.VendorIPs) == 0 {
		t.Fatal("VendorIPs is empty")
	}
	for _, cidr := range starterassets.VendorIPs {
		_, net, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Errorf("not a CIDR: %q (%v)", cidr, err)
			continue
		}
		ones, _ := net.Mask.Size()
		if ones == 0 {
			t.Errorf("CIDR %q is /0 — bogon-match everything", cidr)
		}
	}
}

func TestNginx404IsPlainStatic(t *testing.T) {
	body := string(starterassets.Nginx404)
	for _, forbidden := range []string{"<script", "<form", "http://", "https://"} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Errorf("404 body contains forbidden token %q", forbidden)
		}
	}
	if !strings.Contains(body, "404 Not Found") {
		t.Errorf("404 body missing title")
	}
}

func TestInstallCreatesFileThenNoops(t *testing.T) {
	dir := t.TempDir()
	warns, err := starterassets.Install(dir, false)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(warns) != 0 {
		t.Fatalf("first install warnings: %v", warns)
	}
	target := filepath.Join(dir, "static-defaults", "404.html")
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if string(got) != string(starterassets.Nginx404) {
		t.Errorf("content mismatch")
	}
	// Second install (same content) is a no-op.
	warns, err = starterassets.Install(dir, false)
	if err != nil || len(warns) != 0 {
		t.Fatalf("second install: err=%v warns=%v", err, warns)
	}
}

func TestInstallSkipsOnDivergenceUnlessForced(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "static-defaults"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "static-defaults", "404.html")
	if err := os.WriteFile(target, []byte("operator override"), 0o644); err != nil {
		t.Fatal(err)
	}
	warns, err := starterassets.Install(dir, false)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(warns) != 1 {
		t.Fatalf("expected 1 warning, got %v", warns)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "operator override" {
		t.Errorf("file overwritten without force")
	}
	warns, err = starterassets.Install(dir, true)
	if err != nil || len(warns) != 0 {
		t.Fatalf("force install: err=%v warns=%v", err, warns)
	}
	got, _ = os.ReadFile(target)
	if string(got) != string(starterassets.Nginx404) {
		t.Errorf("force did not overwrite")
	}
}
