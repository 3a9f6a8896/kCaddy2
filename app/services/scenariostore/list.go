package scenariostore

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"sort"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
)

// resolution is the read-only view used by List and Get. It is computed without
// writing anything, so a GET never creates a directory or file.
type resolution struct {
	dirExists   bool
	names       []string // served scenario stems, sorted
	skipped     int
	kdata       []byte
	kExists     bool
	activeReal  string // "" when no on-disk scenario is active
	virtualName string // name of an active virtual row projected from kcaddy.yaml
}

// resolve reads kcaddy.yaml, the scenarios directory and state.json and works out
// which scenario (real or virtual) is active, without touching the disk otherwise.
func resolve(p Paths) (resolution, error) {
	var r resolution
	if data, err := os.ReadFile(p.ConfigPath); err == nil {
		r.kdata, r.kExists = data, true
	} else if !os.IsNotExist(err) {
		return r, err
	}
	info, err := os.Stat(p.scenariosDir())
	switch {
	case err == nil && info.IsDir():
		r.dirExists = true
	case err != nil && !os.IsNotExist(err):
		return r, err
	}
	if !r.dirExists {
		// No scenarios/ yet: the active row is kcaddy.yaml itself when present.
		if r.kExists {
			r.virtualName = "default"
		}
		return r, nil
	}

	names, skipped, err := scanScenarios(p)
	if err != nil {
		return r, err
	}
	r.names, r.skipped = names, skipped

	st := readState(p) // an active value failing the name regex is already dropped
	switch {
	case st.Active != "" && fileExists(p.scenarioPath(st.Active)):
		r.activeReal = st.Active
	case r.kExists:
		for _, n := range names {
			b, err := os.ReadFile(p.scenarioPath(n))
			if err == nil && bytes.Equal(b, r.kdata) {
				r.activeReal = n
				break
			}
		}
	}
	if r.activeReal == "" && r.kExists {
		r.virtualName = firstFreeName(lowerSet(names))
	}
	return r, nil
}

// scanScenarios lists served scenario stems (sorted) and counts the entries that
// are not regular *.yaml files with a stem matching the name regex.
func scanScenarios(p Paths) (names []string, skipped int, err error) {
	entries, err := os.ReadDir(p.scenariosDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	for _, e := range entries {
		n, ok := servedName(e)
		if !ok {
			skipped++
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	return names, skipped, nil
}

// servedName returns the scenario stem of a directory entry when it is a regular
// *.yaml file whose stem matches the name regex.
func servedName(e os.DirEntry) (string, bool) {
	if !e.Type().IsRegular() {
		return "", false
	}
	stem, ok := strings.CutSuffix(e.Name(), ".yaml")
	if !ok || !validName(stem) {
		return "", false
	}
	return stem, true
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// identity is one listable row before its bytes are read.
type identity struct {
	name    string
	virtual bool
}

func identities(r resolution) []identity {
	ids := make([]identity, 0, len(r.names)+1)
	for _, n := range r.names {
		ids = append(ids, identity{name: n})
	}
	if r.virtualName != "" {
		ids = append(ids, identity{name: r.virtualName, virtual: true})
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].name < ids[j].name })
	return ids
}

// List returns one page of scenarios, sorted by name. It runs under the shared
// read lock so a poll between two writes of one mutation cannot report drift.
func (s *Store) List(ctx context.Context, p Paths, cursor string, limit int) (ScenarioPage, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	r, err := resolve(p)
	if err != nil {
		return ScenarioPage{}, err
	}
	ids := identities(r)
	limit = clampLimit(limit)

	start := 0
	if cursor != "" {
		after := decodeCursor(cursor)
		start = sort.Search(len(ids), func(i int) bool { return ids[i].name > after })
	}
	end := len(ids)
	var next *string
	if start+limit < len(ids) {
		end = start + limit
		c := encodeCursor(ids[end-1].name)
		next = &c
	}

	page := ScenarioPage{Skipped: r.skipped, NextCursor: next, Data: []ScenarioRow{}}
	for _, id := range ids[start:end] {
		if row, ok := s.buildRow(p, r, id); ok {
			page.Data = append(page.Data, row)
		}
	}
	return page, nil
}

// buildRow builds one list row, reading and linting the scenario bytes.
func (s *Store) buildRow(p Paths, r resolution, id identity) (ScenarioRow, bool) {
	if id.virtual {
		return s.buildVirtual(p, r, id.name).ScenarioRow, true
	}
	data, err := os.ReadFile(p.scenarioPath(id.name))
	if err != nil {
		return ScenarioRow{}, false // removed between scan and read
	}
	return s.buildReal(p, r, id.name, data).ScenarioRow, true
}

// buildReal builds the detail of an on-disk scenario from its bytes.
func (s *Store) buildReal(p Paths, r resolution, name string, data []byte) ScenarioDetail {
	pr := project(data, p.lintContent(data))
	active := name == r.activeReal
	row := ScenarioRow{
		Name: name, Active: active,
		SHA256: sha256Hex(data), SizeBytes: int64(len(data)),
		Valid: pr.valid, ErrorCount: pr.errorCount, WarningCount: pr.warningCount,
		ObjectCount: pr.objectCount, Description: pr.description,
	}
	if info, err := os.Stat(p.scenarioPath(name)); err == nil {
		mt := info.ModTime().UTC()
		row.Mtime = &mt
	}
	if active {
		row.InSync = boolPtr(r.kExists && bytes.Equal(data, r.kdata))
	}
	return ScenarioDetail{ScenarioRow: row, Content: string(data), Issues: pr.issues, ComponentCounts: pr.componentCounts}
}

// buildVirtual builds the detail of a virtual row projected from kcaddy.yaml.
func (s *Store) buildVirtual(p Paths, r resolution, name string) ScenarioDetail {
	data := r.kdata
	pr := project(data, p.lintContent(data))
	row := ScenarioRow{
		Name: name, Active: true, Virtual: true, InSync: boolPtr(true),
		SHA256: sha256Hex(data), SizeBytes: int64(len(data)),
		Valid: pr.valid, ErrorCount: pr.errorCount, WarningCount: pr.warningCount,
		ObjectCount: pr.objectCount, Description: pr.description,
	}
	if info, err := os.Stat(p.ConfigPath); err == nil {
		mt := info.ModTime().UTC()
		row.Mtime = &mt
	}
	return ScenarioDetail{ScenarioRow: row, Content: string(data), Issues: pr.issues, ComponentCounts: pr.componentCounts}
}

func encodeCursor(name string) string { return base64.RawURLEncoding.EncodeToString([]byte(name)) }

func decodeCursor(c string) string {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return ""
	}
	return string(b)
}

func clampLimit(n int) int {
	switch {
	case n <= 0:
		return 50
	case n > 200:
		return 200
	default:
		return n
	}
}
