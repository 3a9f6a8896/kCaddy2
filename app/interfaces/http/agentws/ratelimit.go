package agentws

import (
	"net"
	"net/http"
	"sync"

	"golang.org/x/time/rate"
)

// upgradeLimiter rate-limits WS upgrade attempts per source IP. Distinct from
// httpapi's private ipRateLimiter — agentws owns its own limiter so it has no
// import edge back into the browser-facing httpapi package.
type upgradeLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	r        rate.Limit
	b        int
}

func newUpgradeLimiter(rps float64, burst int) *upgradeLimiter {
	return &upgradeLimiter{
		limiters: make(map[string]*rate.Limiter),
		r:        rate.Limit(rps),
		b:        burst,
	}
}

func (l *upgradeLimiter) allow(ip string) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	lim, ok := l.limiters[ip]
	if !ok {
		lim = rate.NewLimiter(l.r, l.b)
		l.limiters[ip] = lim
	}
	l.mu.Unlock()
	return lim.Allow()
}

func clientIP(r *http.Request) string {
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && ip != "" {
		return ip
	}
	return r.RemoteAddr
}
