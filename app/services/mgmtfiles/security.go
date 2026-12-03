package mgmtfiles

import (
	"net"
	"strings"
	"sync"

	"go.uber.org/zap"
	"golang.org/x/time/rate"
)

const (
	// MgmtActionHeader is the CSRF header name required on mutations.
	MgmtActionHeader = "X-KCaddy-Mgmt-Action"

	// MgmtActionHeaderValue is the required header value for mutations.
	MgmtActionHeaderValue = "1"

	// DefaultMutationRateRPS is the per-client-IP token-bucket rate for mutations (P6).
	DefaultMutationRateRPS = 10.0
)

// MutationCtx carries security context for a single mutating call.
type MutationCtx struct {
	Op         string // write, create, upload, duplicate, move, delete
	ClientIP   string
	CSRFHeader string
}

// mutationLimiter is a per-IP token bucket for mutation calls.
type mutationLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	r        rate.Limit
	burst    int
}

func newMutationLimiter(rps float64, burst int) *mutationLimiter {
	if burst < 1 {
		burst = 1
	}
	return &mutationLimiter{
		limiters: make(map[string]*rate.Limiter),
		r:        rate.Limit(rps),
		burst:    burst,
	}
}

func (l *mutationLimiter) allow(ip string) bool {
	if l == nil || l.r <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.limiters[ip]
	if !ok {
		lim = rate.NewLimiter(l.r, l.burst)
		l.limiters[ip] = lim
	}
	return lim.Allow()
}

func normalizeClientIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if host, _, err := net.SplitHostPort(ip); err == nil && host != "" {
		return host
	}
	return ip
}

func validCSRFHeader(value string) bool {
	return value == MgmtActionHeaderValue
}

func (s *Service) checkMutation(ctx MutationCtx, root string, relPath string, bytes int64) error {
	if s == nil {
		return ErrRootsUnavailable
	}
	if !validCSRFHeader(ctx.CSRFHeader) {
		s.auditMutation(ctx, root, relPath, bytes, "denied_csrf")
		return ErrCSRFRequired
	}
	if !s.mutationsAllowed() {
		s.auditMutation(ctx, root, relPath, bytes, "denied_bind_gate")
		return ErrMutationBindDenied
	}
	ip := normalizeClientIP(ctx.ClientIP)
	if s.limiter != nil && !s.limiter.allow(ip) {
		s.auditMutation(ctx, root, relPath, bytes, "denied_rate_limit")
		return ErrRateLimited
	}
	return nil
}

func (s *Service) auditMutation(ctx MutationCtx, root, relPath string, bytes int64, outcome string) {
	if s == nil || s.logger == nil {
		return
	}
	s.logger.Info("mgmtfiles mutation",
		zap.String("op", ctx.Op),
		zap.String("root", root),
		zap.String("rel_path", relPath),
		zap.Int64("bytes", bytes),
		zap.String("client_ip", normalizeClientIP(ctx.ClientIP)),
		zap.String("outcome", outcome),
	)
}

func (s *Service) auditSuccess(ctx MutationCtx, root, relPath string, bytes int64) {
	s.auditMutation(ctx, root, relPath, bytes, "success")
}

func (s *Service) auditError(ctx MutationCtx, root, relPath string, bytes int64, err error) {
	outcome := "error"
	switch {
	case err == nil:
		outcome = "success"
	case err == ErrForbidden, err == ErrCSRFRequired, err == ErrMutationBindDenied:
		outcome = "denied"
	case err == ErrRateLimited:
		outcome = "denied_rate_limit"
	case err == ErrConflict:
		outcome = "conflict"
	}
	s.auditMutation(ctx, root, relPath, bytes, outcome)
}
