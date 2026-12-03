package scenariostore

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
)

// trashStemRE matches a character that is not allowed in a trash stem. Such
// characters become "_".
var trashStemRE = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// maxTrashStem caps the sanitised stem length, in bytes (ASCII after sanitise).
const maxTrashStem = 64

// sanitizeStem maps a stem to [A-Za-z0-9_-] (other characters become "_") and
// caps it at maxTrashStem. An empty result becomes "_" so a name is always present.
func sanitizeStem(stem string) string {
	s := trashStemRE.ReplaceAllString(stem, "_")
	if len(s) > maxTrashStem {
		s = s[:maxTrashStem]
	}
	if s == "" {
		s = "_"
	}
	return s
}

// trashName builds a unique trash file name:
// <UTC yyyymmddThhmmssZ>-<kind>-<stem>-<8 random hex>.yaml. The random suffix
// keeps two deletes of same-named scenarios in the same second distinct.
func trashName(kind, stem string) (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	ts := time.Now().UTC().Format("20060102T150405Z")
	return ts + "-" + kind + "-" + sanitizeStem(stem) + "-" + hex.EncodeToString(b[:]) + ".yaml", nil
}

// trashWrite copies data into a new .trash/ file with exclusive create and
// returns its path relative to the store dir. It never overwrites.
func (s *Store) trashWrite(p Paths, kind, stem string, data []byte) (rel string, err error) {
	if err := os.MkdirAll(p.trashDir(), 0o700); err != nil {
		return "", err
	}
	name, err := trashName(kind, stem)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(p.trashDir(), name)
	if err := atomicfile.WriteExclusive(abs, data, 0o600); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(".trash", name)), nil
}

// trashMove moves srcPath into .trash/ by copying its bytes to a new trash file
// (exclusive create) and then unlinking the original. The content is written to
// trash before the source is removed, so the data always survives (soft delete).
func (s *Store) trashMove(p Paths, kind, stem, srcPath string) (rel string, err error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}
	rel, err = s.trashWrite(p, kind, stem, data)
	if err != nil {
		return "", err
	}
	if err := os.Remove(srcPath); err != nil {
		return "", err
	}
	return rel, nil
}
