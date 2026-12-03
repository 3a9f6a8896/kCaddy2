package scenariostore

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
)

// scenarioNameRE is the scenario name grammar. Uniqueness is case-insensitive.
var scenarioNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// validName reports whether s is a legal scenario name. A path is built only
// after this passes, so a name can never contain a path separator or "..".
func validName(s string) bool { return scenarioNameRE.MatchString(s) }

// pendingOp is a mutation that must be recovered before the next one. The op
// dispatches through recoverRegistry; later stories extend it.
type pendingOp struct {
	Op   string `json:"op"`
	From string `json:"from"`
	To   string `json:"to"`
}

// storeState is the parsed state.json.
type storeState struct {
	Active  string     `json:"active"`
	Pending *pendingOp `json:"pending"`
}

// readState reads state.json tolerantly: a missing or unparsable file is the
// zero state, and an active value that fails the name regex is treated as empty.
func readState(p Paths) storeState {
	var st storeState
	data, err := os.ReadFile(p.statePath())
	if err != nil {
		return storeState{}
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return storeState{}
	}
	if st.Active != "" && !validName(st.Active) {
		st.Active = ""
	}
	return st
}

// writeState writes state.json atomically. The store dir must already exist.
func writeState(p Paths, st storeState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(p.statePath(), data, 0o600)
}

// firstFreeName returns the first name of default, default-2, default-3, … that
// is not in existing. existing is keyed by lowercase name (case-insensitive).
func firstFreeName(existing map[string]bool) string {
	if !existing["default"] {
		return "default"
	}
	for i := 2; ; i++ {
		n := fmt.Sprintf("default-%d", i)
		if !existing[strings.ToLower(n)] {
			return n
		}
	}
}

// lowerSet returns the set of names lowercased.
func lowerSet(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[strings.ToLower(n)] = true
	}
	return out
}
