//go:build !duckdb

package globallogger

import "context"

// List is unavailable without the duckdb build tag.
func (s *Service) List(ctx context.Context, params ListParams) (*ListResult, error) {
	_ = ctx
	_ = params
	_ = s
	return nil, ErrNotBuilt
}

// Get is unavailable without the duckdb build tag.
func (s *Service) Get(ctx context.Context, id string) (*Detail, error) {
	_ = ctx
	_ = id
	_ = s
	return nil, ErrNotBuilt
}

// Count is unavailable without the duckdb build tag.
func (s *Service) Count(ctx context.Context) (*CountResult, error) {
	_ = ctx
	_ = s
	return nil, ErrNotBuilt
}

// DistinctFingerprints is unavailable without the duckdb build tag.
func (s *Service) DistinctFingerprints(ctx context.Context) ([]Fingerprint, error) {
	_ = ctx
	_ = s
	return nil, ErrNotBuilt
}
