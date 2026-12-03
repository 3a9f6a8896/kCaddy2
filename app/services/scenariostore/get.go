package scenariostore

import (
	"context"
	"os"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
)

// Get returns one scenario's detail. It never creates a directory or file. The
// name "default" on a fresh engagement (no scenarios/ yet) returns kcaddy.yaml.
func (s *Store) Get(ctx context.Context, p Paths, name string) (ScenarioDetail, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	if !validName(name) {
		return ScenarioDetail{}, ErrNotFound
	}
	r, err := resolve(p)
	if err != nil {
		return ScenarioDetail{}, err
	}
	if data, err := os.ReadFile(p.scenarioPath(name)); err == nil {
		return s.buildReal(p, r, name, data), nil
	} else if !os.IsNotExist(err) {
		return ScenarioDetail{}, err
	}
	if r.kExists && name == r.virtualName {
		return s.buildVirtual(p, r, name), nil
	}
	return ScenarioDetail{}, ErrNotFound
}
