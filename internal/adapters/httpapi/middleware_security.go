package httpapi

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/opsdock/internal/kernel"
)

// FeatureFilter lets an optional Edition plugin dynamically gate capabilities and HTTP routes.
type FeatureFilter interface {
	ActiveEdition(ctx context.Context) (edition string, revision int64)
	IsFeatureAllowed(ctx context.Context, featureKey string) bool
	IsPluginAllowed(ctx context.Context, pluginID string) bool
}

// securityHeadersMiddleware adds standard production defense-in-depth HTTP headers.
func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

type rateBucket struct {
	tokens   float64
	lastTick time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	perMin  int
	buckets map[string]*rateBucket
}

func newRateLimiter(perMin int) *rateLimiter {
	if perMin <= 0 {
		perMin = 600
	}
	return &rateLimiter{
		perMin:  perMin,
		buckets: make(map[string]*rateBucket),
	}
}

func (rl *rateLimiter) allow(key string) (bool, int) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[key]
	if !ok {
		b = &rateBucket{tokens: float64(rl.perMin), lastTick: now}
		rl.buckets[key] = b
	}
	elapsed := now.Sub(b.lastTick).Seconds()
	refill := elapsed * (float64(rl.perMin) / 60.0)
	b.tokens += refill
	if b.tokens > float64(rl.perMin) {
		b.tokens = float64(rl.perMin)
	}
	b.lastTick = now
	if b.tokens < 1.0 {
		return false, 0
	}
	b.tokens -= 1.0
	return true, int(b.tokens)
}

func (s *Server) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.limiter == nil || strings.HasPrefix(r.URL.Path, "/health/") {
			next.ServeHTTP(w, r)
			return
		}
		// Never throttle static frontend asset downloads
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		ok, rem := s.limiter.allow(host)
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(s.limiter.perMin))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rem))
		if !ok {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"code":    "RATE_LIMITED",
				"message": fmt.Sprintf("rate limit exceeded (%d req/min); please retry shortly", s.limiter.perMin),
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

var routeFeatureGates = []struct {
	prefix     string
	featureKey string
}{
	{"/api/v1/ecosystem", "ecosystem.center"},
	{"/api/v1/p3/", "edgeauto.center"},
	{"/api/v1/cloud/", "cloudops.center"},
	{"/api/v1/feature-flags", "cloudops.center"},
	{"/api/v1/api-consumers", "cloudops.center"},
	{"/api/v1/runbooks", "cloudops.center"},
	{"/api/v1/policies/simulate", "cloudops.center"},
	{"/api/v1/opsgov", "opsgov.center"},
	{"/api/v1/insights", "insights.center"},
	{"/api/v1/release-trains", "insights.center"},
	{"/api/v1/multiarch/", "insights.center"},
	{"/api/v1/redis-sources", "insights.center"},
	{"/api/v1/governance", "governance.center"},
	{"/api/v1/rbac/", "rbac.console"},
	{"/api/v1/console/", "rbac.console"},
	{"/api/v1/ops/", "ops.hosts"},
	{"/api/v1/db/", "db.workbench"},
	{"/api/v1/access/", "access.grants"},
	{"/api/v1/gateway/", "gateway.routes"},
	{"/api/v1/ci/pipelines", "ci.builtin"},
	{"/api/v1/approvals", "approval.inbox"},
	{"/api/v1/releases", "release.timeline"},
}

// editionGateMiddleware enforces active edition & feature-switch overrides on the server side.
func (s *Server) editionGateMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.featureFilter == nil {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		for _, gate := range routeFeatureGates {
			if strings.HasPrefix(path, gate.prefix) {
				if !s.featureFilter.IsFeatureAllowed(r.Context(), gate.featureKey) {
					ed, _ := s.featureFilter.ActiveEdition(r.Context())
					WriteError(w, r, kernel.NewError(
						kernel.ErrCodeCapabilityDisabled,
						fmt.Sprintf("feature %q is disabled under current edition (%s) or override switch", gate.featureKey, ed),
					))
					return
				}
				break
			}
		}
		next.ServeHTTP(w, r)
	})
}
