package globallogger

import (
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

// SiteIndexFromDocument builds sitename → group from the last-validated Document.Sites.
// Filename identity uses sitename; group is API metadata only.
func SiteIndexFromDocument(doc *caddyconfig.Document) SiteIndex {
	idx := SiteIndex{}
	if doc == nil {
		return idx
	}
	for _, s := range doc.Sites {
		name := strings.TrimSpace(s.Sitename)
		if name == "" {
			continue
		}
		idx[name] = strings.TrimSpace(s.Group)
	}
	return idx
}

// LookupGroup returns the group pointer for API serialization (nil when unknown/empty).
func (idx SiteIndex) LookupGroup(site string) *string {
	if idx == nil || site == "" {
		return nil
	}
	g, ok := idx[site]
	if !ok || g == "" {
		return nil
	}
	out := g
	return &out
}
