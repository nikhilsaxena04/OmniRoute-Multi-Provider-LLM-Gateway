package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/nikhilsaxena04/omni-router/metrics"
	"github.com/nikhilsaxena04/omni-router/resilience"
)

// ClientRateLimiter enforces per-client/API-key token bucket limits on incoming HTTP requests.
type ClientRateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*resilience.TokenBucket
	capacity float64
	refillPS float64
}

func NewClientRateLimiter(rpm, burst float64) *ClientRateLimiter {
	if rpm <= 0 {
		rpm = 180
	}
	if burst <= 0 {
		burst = 40
	}
	return &ClientRateLimiter{
		buckets:  make(map[string]*resilience.TokenBucket),
		capacity: burst,
		refillPS: rpm / 60.0,
	}
}

func (l *ClientRateLimiter) bucketFor(clientKey string) *resilience.TokenBucket {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buckets) > 4096 {
		// Simple bounded map reset under extreme cardinality
		l.buckets = make(map[string]*resilience.TokenBucket)
	}
	b, ok := l.buckets[clientKey]
	if !ok {
		b = resilience.NewTokenBucket(l.capacity, l.refillPS)
		l.buckets[clientKey] = b
	}
	return b
}

func clientIdentity(r *http.Request) string {
	if tenant := strings.TrimSpace(r.Header.Get("X-OmniRoute-Tenant")); tenant != "" {
		return "tenant:" + tenant
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		return "auth:" + auth
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return "ip:" + host
	}
	return "ip:" + r.RemoteAddr
}

func (l *ClientRateLimiter) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l == nil {
			next.ServeHTTP(w, r)
			return
		}
		bucket := l.bucketFor(clientIdentity(r))
		allowed := bucket.Allow()
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(bucket.Capacity()))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(bucket.Remaining()))

		if !allowed {
			metrics.RateLimitRejectionsTotal.WithLabelValues("client").Inc()
			w.Header().Set("Retry-After", "2")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{
					"message": "Client rate limit exceeded (token bucket throttled). Retry shortly.",
					"type":    "rate_limit_error",
					"code":    "rate_limit_exceeded",
				},
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequestContext adds X-Request-Id and permissive/configurable CORS headers so web apps and SDKs work seamlessly.
func RequestContext(allowedOrigins string, next http.Handler) http.Handler {
	if strings.TrimSpace(allowedOrigins) == "" {
		allowedOrigins = "*"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if reqID == "" {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			reqID = fmt.Sprintf("req_%s", hex.EncodeToString(b))
		}
		w.Header().Set("X-Request-Id", reqID)
		w.Header().Set("Access-Control-Allow-Origin", allowedOrigins)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key, X-Request-Id, X-OmniRoute-Cache, X-OmniRoute-Cache-Threshold, X-OmniRoute-Strategy, X-OmniRoute-Tenant, X-OmniRoute-Format, X-OmniRoute-Session")
		w.Header().Set("Access-Control-Expose-Headers", "X-Request-Id, X-OmniRoute-Provider, X-OmniRoute-Model, X-OmniRoute-Cache, X-OmniRoute-Cache-Similarity, X-OmniRoute-Cost-USD, X-OmniRoute-Cost-Saved-USD, X-OmniRoute-Failover-Count, X-OmniRoute-Latency-Ms, X-RateLimit-Limit, X-RateLimit-Remaining")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
