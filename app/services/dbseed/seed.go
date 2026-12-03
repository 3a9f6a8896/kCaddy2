package dbseed

import (
	"context"
	"fmt"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/store"
)

// Domain flags for partial seeding.
type Domain string

const (
	DomainUsers       Domain = "users"
	DomainEngagements Domain = "engagements"
	DomainLogs        Domain = "logs"
	DomainSettings    Domain = "settings"
)

// Options controls SeedAll behavior.
type Options struct {
	Only []Domain
}

func (o Options) wants(d Domain) bool {
	if len(o.Only) == 0 {
		return true
	}
	for _, x := range o.Only {
		if x == d {
			return true
		}
	}
	return false
}

// SeedAll runs selected domain seeders idempotently.
func SeedAll(ctx context.Context, db *store.DB, opts Options) error {
	if opts.wants(DomainUsers) {
		if err := store.SeedDevAccounts(ctx, db); err != nil {
			return err
		}
	}
	if opts.wants(DomainEngagements) {
		if err := SeedEngagements(ctx, db); err != nil {
			return err
		}
	}
	if opts.wants(DomainLogs) {
		if err := SeedLogs(ctx, db); err != nil {
			return err
		}
	}
	if opts.wants(DomainSettings) {
		if err := SeedSettings(ctx, db); err != nil {
			return err
		}
	}
	return nil
}

// ParseDomains splits comma-separated domain names.
func ParseDomains(raw string) ([]Domain, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var out []Domain
	for _, part := range strings.Split(raw, ",") {
		switch strings.TrimSpace(part) {
		case "users":
			out = append(out, DomainUsers)
		case "engagements":
			out = append(out, DomainEngagements)
		case "logs":
			out = append(out, DomainLogs)
		case "settings":
			out = append(out, DomainSettings)
		default:
			return nil, fmt.Errorf("unknown seed domain %q", part)
		}
	}
	return out, nil
}
