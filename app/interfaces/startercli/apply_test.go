package startercli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/startercli"
	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"github.com/spf13/cobra"
)

func newRoot() *cobra.Command {
	r := &cobra.Command{Use: "kcaddy"}
	startercli.Register(r)
	return r
}

func TestStarterListTabular(t *testing.T) {
	r := newRoot()
	var out bytes.Buffer
	r.SetArgs([]string{"starter", "list"})
	r.SetOut(&out)
	r.SetErr(&out)
	if err := r.Execute(); err != nil {
		t.Fatalf("exec: %v", err)
	}
	if !strings.Contains(out.String(), "c2-generic") {
		t.Errorf("c2-generic missing from list: %s", out.String())
	}
}

func TestStarterListJSONManifest(t *testing.T) {
	r := newRoot()
	var out bytes.Buffer
	r.SetArgs([]string{"starter", "list", "--json"})
	r.SetOut(&out)
	r.SetErr(&out)
	if err := r.Execute(); err != nil {
		t.Fatalf("exec: %v", err)
	}
	// Byte-identical to ManifestJSON for the shared generated-at stamp.
	want, _ := scenariostore.ManifestJSON("2026-12-01")
	if !bytes.Equal(out.Bytes(), want) {
		t.Errorf("JSON manifest not byte-identical\n got: %q\nwant: %q", out.Bytes(), want)
	}
	var m scenariostore.Manifest
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatalf("manifest JSON invalid: %v", err)
	}
	if m.ManifestVersion != "1" || len(m.Starters) == 0 {
		t.Errorf("manifest malformed: %+v", m)
	}
}

func TestStarterApplyC2GenericToStdout(t *testing.T) {
	r := newRoot()
	var out, errb bytes.Buffer
	r.SetArgs([]string{
		"starter", "apply", "c2-generic",
		"--var", "scheme=https",
		"--var", "port=443",
		"--var", "domains=example.com",
		"--var", "c2_path=/update/v2/telemetry/check",
		"--var", "upstream_url=https://example.net/api",
		"--output", "-",
	})
	r.SetOut(&out)
	r.SetErr(&errb)
	if err := r.Execute(); err != nil {
		t.Fatalf("exec: %v  stderr=%s", err, errb.String())
	}
	y := out.String()
	for _, want := range []string{"c2_upstream", "example.com", "/update/v2/telemetry/check"} {
		if !strings.Contains(y, want) {
			t.Errorf("stdout missing %q", want)
		}
	}
}

func TestStarterApplyDomainFromFile(t *testing.T) {
	dir := t.TempDir()
	dfile := filepath.Join(dir, "d.txt")
	if err := os.WriteFile(dfile, []byte("a.example.com\nb.example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(dir, "out.yaml")
	r := newRoot()
	var out, errb bytes.Buffer
	r.SetArgs([]string{
		"starter", "apply", "c2-generic",
		"--var", "scheme=https",
		"--var", "port=443",
		"--var", "c2_path=/x",
		"--var", "upstream_url=https://example.net",
		"--domain-from-file", dfile,
		"--output", outFile,
	})
	r.SetOut(&out)
	r.SetErr(&errb)
	if err := r.Execute(); err != nil {
		t.Fatalf("exec: %v  stderr=%s", err, errb.String())
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "a.example.com") || !strings.Contains(string(got), "b.example.com") {
		t.Errorf("file missing domains: %s", got)
	}
}

func TestStarterApplyRefusesOverwriteWithoutForce(t *testing.T) {
	dir := t.TempDir()
	outFile := filepath.Join(dir, "out.yaml")
	if err := os.WriteFile(outFile, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newRoot()
	var errb bytes.Buffer
	r.SetArgs([]string{
		"starter", "apply", "c2-generic",
		"--var", "scheme=https",
		"--var", "port=443",
		"--var", "domains=example.com",
		"--var", "c2_path=/x",
		"--var", "upstream_url=https://example.net",
		"--output", outFile,
	})
	r.SetOut(&bytes.Buffer{})
	r.SetErr(&errb)
	if err := r.Execute(); err == nil {
		t.Fatalf("expected error for overwrite without --force")
	}
}

func TestStarterApplyFieldErrorExit(t *testing.T) {
	r := newRoot()
	var out, errb bytes.Buffer
	r.SetArgs([]string{
		"starter", "apply", "c2-generic",
		"--var", "scheme=https",
		"--var", "port=443",
		"--var", "domains=example.com",
		"--var", "c2_path=/x",
		"--var", "upstream_url=http://127.0.0.1",
		"--output", "-",
	})
	r.SetOut(&out)
	r.SetErr(&errb)
	if err := r.Execute(); err == nil {
		t.Fatalf("expected render error")
	}
	if !strings.Contains(errb.String(), "upstream_url") {
		t.Errorf("stderr missing field error for upstream_url: %s", errb.String())
	}
}
