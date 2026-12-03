package globallogger

import (
	"regexp"
	"strings"
	"time"
)

const (
	KindIP  = "ip"
	KindUA  = "ua"
	KindJA4 = "ja4"
)

// ja4ValuePattern is the catalog JA4 shape (10_12_12). Invalid values are skipped.
var ja4ValuePattern = regexp.MustCompile(`^[a-z0-9]{10}_[a-f0-9]{12}_[a-f0-9]{12}$`)

// FingerprintHit is one observed ip/ua/ja4 value from a parsed log row.
type FingerprintHit struct {
	Kind              string
	Value             string
	SeenAt            time.Time
	Site              string
	JA4Overridden     bool
	JA4OverrideHeader string
}

// Fingerprint is a unique catalog candidate (last-seen site/timestamps win).
type Fingerprint struct {
	Kind              string
	Value             string
	FirstSeenAt       time.Time
	LastSeenAt        time.Time
	LastSeenSite      string
	JA4Overridden     bool
	JA4OverrideHeader string
}

// ValidJA4 reports whether value matches the 10_12_12 catalog regex.
func ValidJA4(value string) bool {
	return ja4ValuePattern.MatchString(value)
}

// HitsFromParsed extracts ip/ua/ja4 hits from parsed ListItem-equivalent fields.
// Empty values are skipped. Empty JA4 (including override-empty) is skipped.
// JA4 that does not match 10_12_12 is skipped. JA4H is never emitted as a kind.
func HitsFromParsed(site, remoteIP, userAgent, ja4 string, ts time.Time, ja4Overridden bool, ja4OverrideHeader string) []FingerprintHit {
	var hits []FingerprintHit
	if ip := strings.TrimSpace(remoteIP); ip != "" {
		hits = append(hits, FingerprintHit{Kind: KindIP, Value: ip, SeenAt: ts, Site: site})
	}
	if ua := strings.TrimSpace(userAgent); ua != "" {
		hits = append(hits, FingerprintHit{Kind: KindUA, Value: ua, SeenAt: ts, Site: site})
	}
	if v := strings.TrimSpace(ja4); v != "" && ValidJA4(v) {
		hits = append(hits, FingerprintHit{
			Kind:              KindJA4,
			Value:             v,
			SeenAt:            ts,
			Site:              site,
			JA4Overridden:     ja4Overridden,
			JA4OverrideHeader: strings.TrimSpace(ja4OverrideHeader),
		})
	}
	return hits
}

// CollectDistinctFingerprints folds hits into unique (kind, value) fingerprints.
// Last-seen timestamp wins for site and JA4 provenance; first-seen is the earliest ts.
func CollectDistinctFingerprints(hits []FingerprintHit) []Fingerprint {
	type key struct{ kind, value string }
	seen := make(map[key]*Fingerprint, len(hits))
	order := make([]key, 0, len(hits))
	for _, h := range hits {
		if h.Kind == "" || strings.TrimSpace(h.Value) == "" {
			continue
		}
		if h.Kind == KindJA4 && !ValidJA4(h.Value) {
			continue
		}
		if h.Kind == "ja4h" {
			continue
		}
		k := key{h.Kind, h.Value}
		existing, ok := seen[k]
		if !ok {
			fp := Fingerprint{
				Kind:              h.Kind,
				Value:             h.Value,
				FirstSeenAt:       h.SeenAt,
				LastSeenAt:        h.SeenAt,
				LastSeenSite:      h.Site,
				JA4Overridden:     h.JA4Overridden,
				JA4OverrideHeader: h.JA4OverrideHeader,
			}
			seen[k] = &fp
			order = append(order, k)
			continue
		}
		if h.SeenAt.Before(existing.FirstSeenAt) {
			existing.FirstSeenAt = h.SeenAt
		}
		if !h.SeenAt.Before(existing.LastSeenAt) {
			existing.LastSeenAt = h.SeenAt
			existing.LastSeenSite = h.Site
			if h.Kind == KindJA4 {
				existing.JA4Overridden = h.JA4Overridden
				existing.JA4OverrideHeader = h.JA4OverrideHeader
			}
		}
	}
	out := make([]Fingerprint, 0, len(order))
	for _, k := range order {
		out = append(out, *seen[k])
	}
	return out
}
