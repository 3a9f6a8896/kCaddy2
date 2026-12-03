package mgmtsignatures

import (
	"time"

	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
)

const (
	kindIP  = "ip"
	kindUA  = "ua"
	kindJA4 = "ja4"

	originHoneypot = "honeypot"
	verdictBad     = "bad"
)

// Entry is one block-set member. verdict is never written by ComputeBlockSet.
type Entry struct {
	Kind       string
	Value      string
	Origin     string
	LastSeenAt time.Time
}

// BlockSet is the per-kind enforcement set (live rows only).
type BlockSet struct {
	IP  []Entry
	UA  []Entry
	JA4 []Entry
}

// ComputeBlockSet applies Q3 over ListBlockSetCandidates rows. Pure; does not
// write signatures.verdict.
func ComputeBlockSet(rows []gen.ListBlockSetCandidatesRow) BlockSet {
	out := BlockSet{IP: []Entry{}, UA: []Entry{}, JA4: []Entry{}}
	for _, row := range rows {
		if !inBlockSet(row) {
			continue
		}
		e := Entry{Kind: row.Kind, Value: row.Value, Origin: row.Origin, LastSeenAt: row.LastSeenAt}
		switch row.Kind {
		case kindIP:
			out.IP = append(out.IP, e)
		case kindUA:
			out.UA = append(out.UA, e)
		case kindJA4:
			out.JA4 = append(out.JA4, e)
		}
	}
	return out
}

func inBlockSet(row gen.ListBlockSetCandidatesRow) bool {
	if row.OnWhitelist {
		return false
	}
	if row.Origin == originManual && row.Verdict == verdictGood {
		return false
	}
	if row.OnBlacklist {
		return true
	}
	if row.Verdict != verdictBad {
		return false
	}
	switch row.Kind {
	case kindIP:
		return true
	case kindUA, kindJA4:
		return row.Origin == originImport || row.Origin == originManual
	default:
		return false
	}
}
