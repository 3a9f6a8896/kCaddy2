package mgmtsignatures

import (
	"context"
	"database/sql"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	gen "github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
)

// RetentionDeps wires signatures.retain.
type RetentionDeps struct {
	Catalog  Catalog
	Document *caddyconfig.Document
	Now      func() time.Time
	IPCap    int32
	UACap    int32
	JA4Cap   int32
}

// Retention soft-deletes aged good/ingest rows, honeypot overflow, and aged events (R7/R8).
type Retention struct {
	cat                  Catalog
	doc                  *caddyconfig.Document
	now                  func() time.Time
	ipCap, uaCap, ja4Cap int32
}

// NewRetention constructs a retention runner.
func NewRetention(deps RetentionDeps) *Retention {
	now := deps.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	ip, ua, ja4 := deps.IPCap, deps.UACap, deps.JA4Cap
	if ip <= 0 {
		ip = int32(kindCap(kindIP))
	}
	if ua <= 0 {
		ua = int32(kindCap(kindUA))
	}
	if ja4 <= 0 {
		ja4 = int32(kindCap(kindJA4))
	}
	return &Retention{cat: deps.Catalog, doc: deps.Document, now: now, ipCap: ip, uaCap: ua, ja4Cap: ja4}
}

// Run applies good-row horizon, honeypot overflow, and event retention. No hard DELETE.
func (r *Retention) Run(ctx context.Context) (int64, error) {
	if r == nil || r.cat == nil {
		return 0, nil
	}
	now := r.now().UTC()
	days := 30
	doc := r.doc
	if doc == nil {
		loaded, err := globallogger.LoadRedirectorDocument("")
		if err != nil {
			return 0, err
		}
		doc = loaded
	}
	if doc != nil && doc.Honeypot != nil && doc.Honeypot.RetainDays >= 1 {
		days = doc.Honeypot.RetainDays
	}
	before := now.AddDate(0, 0, -days)
	deletedAt := sql.NullTime{Time: now, Valid: true}

	n, err := r.cat.SoftDeleteAgedGoodSignatures(ctx, gen.SoftDeleteAgedGoodSignaturesParams{
		DeletedAt: deletedAt, UpdatedAt: now, Before: before,
	})
	if err != nil {
		return n, err
	}
	total := n
	for _, kindCapPair := range []struct {
		kind string
		cap  int32
	}{
		{kindIP, r.ipCap},
		{kindUA, r.uaCap},
		{kindJA4, r.ja4Cap},
	} {
		n, err = r.cat.SoftDeleteAgedHoneypotOverflow(ctx, gen.SoftDeleteAgedHoneypotOverflowParams{
			DeletedAt: deletedAt, UpdatedAt: now, Kind: kindCapPair.kind, KindCap: kindCapPair.cap,
		})
		if err != nil {
			return total, err
		}
		total += n
	}
	n, err = r.cat.SoftDeleteAgedSignatureEvents(ctx, gen.SoftDeleteAgedSignatureEventsParams{
		DeletedAt: deletedAt, Before: before,
	})
	if err != nil {
		return total, err
	}
	return total + n, nil
}
