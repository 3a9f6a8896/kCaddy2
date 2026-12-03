package caddyconfig

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ValidateRootJail rejects paths.root when it is not under allowedBase.
// allowedBase must be an absolute path (e.g. KCADDY_ROOT or the config file directory).
func ValidateRootJail(doc *Document, allowedBase string, bag *IssueBag) {
	if doc == nil || doc.Paths == nil {
		return
	}
	root := strings.TrimSpace(doc.Paths.Root)
	if root == "" {
		return
	}
	base := strings.TrimSpace(allowedBase)
	if base == "" {
		return
	}
	base = filepath.Clean(base)
	root = filepath.Clean(root)
	rel, err := filepath.Rel(base, root)
	if err != nil {
		bag.Add(Issue{
			Path: "paths.root", Message: fmt.Sprintf("paths.root must be under %s", base),
			Code: "paths.root_jail", Received: root, ReceivedKind: "string",
		})
		return
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		bag.Add(Issue{
			Path: "paths.root", Message: fmt.Sprintf("paths.root must be under %s", base),
			Code: "paths.root_jail", Received: root, ReceivedKind: "string",
		})
	}
}
