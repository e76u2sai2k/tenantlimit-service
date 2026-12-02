package ratelimit

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"
)

// TenantFunc derives the bucket key for a request. The returned key must be
// stable for a tenant; an empty key falls back to RemoteAddr.
type TenantFunc func(*http.Request) string

// Middleware rejects requests whose tenant bucket is empty with 429 and a
// Retry-After header, and otherwise calls next.
func Middleware(l *Limiter, tenant TenantFunc) func(http.Handler) http.Handler {
	if tenant == nil {
		tenant = RemoteAddr
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := tenant(r)
			if key == "" {
				key = RemoteAddr(r)
			}
			if !l.Allow(key) {
				reject(w, l, key)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RemoteAddr keys tenants by the host part of the request address, ignoring
// the source port.
func RemoteAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func reject(w http.ResponseWriter, l *Limiter, tenant string) {
	wait := l.RetryAfter(tenant, 1)
	if wait < time.Second {
		wait = time.Second
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":  "rate limit exceeded",
		"tenant": tenant,
	})
}
