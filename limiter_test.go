package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func testLimiter(t *testing.T, cfg Config) (*Limiter, *time.Time) {
	t.Helper()
	l, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	now := time.Unix(0, 0)
	l.clock = func() time.Time { return now }
	return l, &now
}

func TestAllowNRejectsWhenDrained(t *testing.T) {
	l, _ := testLimiter(t, Config{Burst: 3, Refill: 1, RefillInterval: time.Second})

	for i := range 3 {
		if !l.Allow("acme") {
			t.Fatalf("request %d should pass", i)
		}
	}
	if l.Allow("acme") {
		t.Fatal("fourth request should be limited")
	}
	if !l.Allow("globex") {
		t.Fatal("other tenant must not be affected")
	}
}

func TestRefillOverTime(t *testing.T) {
	l, now := testLimiter(t, Config{Burst: 2, Refill: 1, RefillInterval: time.Second})
	l.AllowN("acme", 2)

	if l.Allow("acme") {
		t.Fatal("bucket should be empty")
	}
	if got := l.RetryAfter("acme", 1); got != time.Second {
		t.Fatalf("RetryAfter = %v, want 1s", got)
	}

	*now = now.Add(time.Second)
	if !l.Allow("acme") {
		t.Fatal("one token should have refilled")
	}
}

func TestSweepEvictsIdleTenants(t *testing.T) {
	l, now := testLimiter(t, Config{
		Burst: 1, Refill: 1, RefillInterval: time.Second, IdleTTL: 5 * time.Second,
	})
	l.Allow("idle")
	*now = now.Add(10 * time.Second)
	l.Allow("busy")

	if removed := l.Sweep(); removed != 1 {
		t.Fatalf("Sweep removed %d buckets, want 1", removed)
	}
	if l.Len() != 1 {
		t.Fatalf("Len = %d, want 1", l.Len())
	}
}

func TestMiddlewareSetsRetryAfter(t *testing.T) {
	l, _ := testLimiter(t, Config{Burst: 1, Refill: 1, RefillInterval: time.Minute})
	h := Middleware(l, func(r *http.Request) string {
		return r.Header.Get("X-Tenant-Id")
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Tenant-Id", "acme")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("first request = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second request = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("Retry-After = %q, want 60", rec.Header().Get("Retry-After"))
	}
}
