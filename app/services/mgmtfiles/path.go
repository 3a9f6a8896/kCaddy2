package mgmtfiles

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// ValidateRelPath checks OpenAPI MgmtFileRelativePath grammar before any jail access.
func ValidateRelPath(path string) error {
	if strings.ContainsRune(path, '\x00') {
		return ErrBadPath
	}
	if strings.Contains(path, "\\") {
		return ErrBadPath
	}
	if strings.HasPrefix(path, "/") {
		return ErrBadPath
	}
	if path == "" {
		return nil
	}
	if strings.Contains(path, "..") {
		for _, seg := range strings.Split(path, "/") {
			if seg == ".." {
				return ErrBadPath
			}
		}
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "" {
			continue
		}
		if isEncodedDotTraversal(seg) {
			return ErrBadPath
		}
	}
	if !utf8.ValidString(path) {
		return ErrBadPath
	}
	return nil
}

func isEncodedDotTraversal(seg string) bool {
	decoded, err := url.PathUnescape(seg)
	if err != nil {
		return false
	}
	return decoded == "." || decoded == ".."
}

// joinRel joins parent and child into a relative POSIX path within the jail.
func joinRel(parent, child string) string {
	if parent == "" {
		return child
	}
	if child == "" {
		return parent
	}
	return parent + "/" + child
}

// pathSegments splits a relative path into non-empty segments.
func pathSegments(path string) []string {
	if path == "" {
		return nil
	}
	parts := strings.Split(path, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" && p != "." {
			out = append(out, p)
		}
	}
	return out
}
