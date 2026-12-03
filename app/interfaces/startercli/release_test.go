package startercli_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/scenariostore"
	"gopkg.in/yaml.v3"
)

func TestGoreleaserArchivesIncludeStartersManifest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Archives []struct {
			Files []string `yaml:"files"`
		} `yaml:"archives"`
		Before any `yaml:"before"`
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Before != nil {
		t.Error("before.hooks must stay unset (see .goreleaser.yaml header)")
	}
	for _, a := range cfg.Archives {
		for _, f := range a.Files {
			if f == "starters.json" {
				return
			}
		}
	}
	t.Error("starters.json missing from archives.files in .goreleaser.yaml")
}

// KCADDY_ARCHIVE points at a built release tar.gz; the release workflow sets it.
func TestArchiveContainsStartersManifest(t *testing.T) {
	path := os.Getenv("KCADDY_ARCHIVE")
	if path == "" {
		t.Skip("KCADDY_ARCHIVE not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			t.Fatal("starters.json not found in archive")
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimPrefix(h.Name, "./") != "starters.json" {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		var m scenariostore.Manifest
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("starters.json invalid JSON: %v", err)
		}
		if m.ManifestVersion == "" || len(m.Starters) == 0 {
			t.Errorf("starters.json malformed: %+v", m)
		}
		return
	}
}

func TestStarterListJSONGeneratedAtFlag(t *testing.T) {
	r := newRoot()
	var out bytes.Buffer
	r.SetArgs([]string{"starter", "list", "--json", "--generated-at", "2031-02-03"})
	r.SetOut(&out)
	r.SetErr(&out)
	if err := r.Execute(); err != nil {
		t.Fatal(err)
	}
	want, _ := scenariostore.ManifestJSON("2031-02-03")
	if !bytes.Equal(out.Bytes(), want) {
		t.Errorf("flag not applied: %q", out.Bytes())
	}
}
