// Package scenariostore is the on-disk store of engagement scenarios. A scenario
// is one complete real-schema kcaddy.yaml kept as a plain file; exactly one is
// active and is what the engagement's kcaddy.yaml holds.
//
// Layout, the same for every engagement:
//
//	<store dir>/
//	  state.json                      {"active":"<name>","pending":{…}}
//	  scenarios/<name>.yaml           complete kcaddy.yaml
//	  templates/<section>/<name>.yaml (S22)
//	  .trash/                         (S15)
//	<Paths.ConfigPath>                active copy
//
// The Store is stateless; concurrency control is the process-wide keyed lock of
// app/platform/atomicfile, keyed by atomicfile.Key(ConfigPath). Reads run under
// RLock; mutations under Lock. The store writes files only through atomicfile; it
// never calls mgmt.WriteConfig and never modifies kcaddy.yaml here.
package scenariostore

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

// Errors mapped by the HTTP layer to stable store error codes.
var (
	ErrNotFound     = errors.New("scenariostore: not found")
	ErrInvalidName  = errors.New("scenariostore: invalid scenario name")
	ErrNameExists   = errors.New("scenariostore: scenario name already exists")
	ErrLimitReached = errors.New("scenariostore: scenario limit reached")
	ErrBadRequest   = errors.New("scenariostore: bad request")
)

// maxScenarios caps the number of scenarios in one engagement.
const maxScenarios = 200

// ValidationError carries the lint issues that blocked a write. It maps to
// 422 validation_failed. ObjectPath, when set by a component write, is the YAML
// path of the edited object; the HTTP layer flags every issue whose path is not
// under it with outside_object.
type ValidationError struct {
	Issues     []caddyconfig.Issue
	ObjectPath string
}

func (e *ValidationError) Error() string { return "scenariostore: document validation failed" }

// Paths locates one engagement's store on disk.
type Paths struct {
	Dir        string // store dir from engagement.Manager.Dir
	ConfigPath string // active copy (the engagement's kcaddy.yaml)
	JailBase   string // KCADDY_ROOT, else filepath.Dir(ConfigPath)
}

func (p Paths) scenariosDir() string { return filepath.Join(p.Dir, "scenarios") }
func (p Paths) templatesDir() string { return filepath.Join(p.Dir, "templates") }
func (p Paths) trashDir() string     { return filepath.Join(p.Dir, ".trash") }
func (p Paths) statePath() string    { return filepath.Join(p.Dir, "state.json") }
func (p Paths) scenarioPath(n string) string {
	// Callers must have passed validName(n) first: a path is built only after
	// the regex passes, so a name with a separator can never leave the store.
	return filepath.Join(p.scenariosDir(), n+".yaml")
}

// ScenarioRow is one row of the scenario list.
type ScenarioRow struct {
	Name         string
	Active       bool
	InSync       *bool // nil on non-active rows
	Virtual      bool
	SHA256       string
	SizeBytes    int64
	Mtime        *time.Time
	Valid        bool
	ErrorCount   int
	WarningCount int
	ObjectCount  int
	Description  string
}

// ScenarioDetail is one scenario with its content, issues and per-section counts.
type ScenarioDetail struct {
	ScenarioRow
	Content         string
	Issues          []caddyconfig.Issue
	ComponentCounts map[string]int
}

// ScenarioPage is one page of a scenario list.
type ScenarioPage struct {
	Data       []ScenarioRow
	NextCursor *string
	Skipped    int
}

// CreateInput is the body of Create. Exactly one source: Content, CopyOf, or
// neither (a seed). Both Content and CopyOf set is ErrBadRequest.
type CreateInput struct {
	Name    string
	Content *string
	CopyOf  *string
}

// Store is the stateless scenario store. Locking lives in atomicfile.
type Store struct{}

// New returns a Store.
func New() *Store { return &Store{} }
