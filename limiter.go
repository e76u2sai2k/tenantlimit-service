// Package ratelimit implements in-process, per-tenant token bucket limiting
// for net/http handlers.
//
// One bucket per tenant key is kept in memory, so limits are per replica, not
// cluster-wide. Tenants that go idle are evicted by Sweep to keep the map
// bounded; run Sweep on a ticker alongside your other background work.
package ratelimit

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

// ErrInvalidConfig is returned by New when Config leaves required fields out.
var ErrInvalidConfig = errors.New("ratelimit: invalid config")

// Config describes one limit: a bucket of Burst capacity that gains Refill
// tokens every RefillInterval.
type Config struct {
	Burst          int
	Refill         int
	RefillInterval time.Duration
	// IdleTTL is how long an untouched bucket survives Sweep. Defaults to
	// 10x RefillInterval.
	IdleTTL time.Duration
}

func (c Config) withDefaults() (Config, error) {
	if c.Burst <= 0 {
		return Config{}, fmt.Errorf("%w: burst must be > 0", ErrInvalidConfig)
	}
	if c.Refill <= 0 || c.Refill > c.Burst {
		return Config{}, fmt.Errorf("%w: refill must be in (0, burst]", ErrInvalidConfig)
	}
	if c.RefillInterval <= 0 {
		return Config{}, fmt.Errorf("%w: refill interval must be > 0", ErrInvalidConfig)
	}
	if c.IdleTTL <= 0 {
		c.IdleTTL = 10 * c.RefillInterval
	}
	return c, nil
}

type bucket struct {
	tokens float64
	last   time.Time
}

// Limiter holds live buckets. It is safe for concurrent use.
type Limiter struct {
	cfg     Config
	clock   func() time.Time
	mu      sync.Mutex
	buckets map[string]*bucket
}

// New validates cfg and returns an empty limiter.
func New(cfg Config) (*Limiter, error) {
	cfg, err := cfg.withDefaults()
	if err != nil {
		return nil, err
	}
	return &Limiter{
		cfg:     cfg,
		clock:   time.Now,
		buckets: make(map[string]*bucket),
	}, nil
}

// Allow charges one token to tenant.
func (l *Limiter) Allow(tenant string) bool {
	return l.AllowN(tenant, 1)
}

// AllowN charges n tokens to tenant and reports whether they were available.
// A fresh tenant starts with a full bucket. n < 1 is rejected.
func (l *Limiter) AllowN(tenant string, n int) bool {
	if n < 1 {
		return false
	}
	now := l.clock()

	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[tenant]
	if !ok {
		b = &bucket{tokens: float64(l.cfg.Burst), last: now}
		l.buckets[tenant] = b
	} else if elapsed := now.Sub(b.last); elapsed > 0 {
		rate := float64(l.cfg.Refill) / float64(l.cfg.RefillInterval)
		b.tokens += rate * float64(elapsed)
		if b.tokens > float64(l.cfg.Burst) {
			b.tokens = float64(l.cfg.Burst)
		}
		b.last = now
	}

	if b.tokens < float64(n) {
		return false
	}
	b.tokens -= float64(n)
	return true
}

// RetryAfter reports how long tenant must wait for n tokens to refill.
// It returns zero when the bucket already holds n tokens.
func (l *Limiter) RetryAfter(tenant string, n int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[tenant]
	if !ok {
		return 0
	}
	missing := float64(n) - b.tokens
	if missing <= 0 {
		return 0
	}
	rate := float64(l.cfg.Refill) / l.cfg.RefillInterval.Seconds() // tokens per second
	return time.Duration(math.Ceil(missing / rate * float64(time.Second)))
}

// Sweep drops buckets untouched for longer than Config.IdleTTL and returns
// how many were evicted.
func (l *Limiter) Sweep() int {
	cutoff := l.clock().Add(-l.cfg.IdleTTL)

	l.mu.Lock()
	defer l.mu.Unlock()

	removed := 0
	for tenant, b := range l.buckets {
		if b.last.Before(cutoff) {
			delete(l.buckets, tenant)
			removed++
		}
	}
	return removed
}

// Len reports the number of live buckets.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
