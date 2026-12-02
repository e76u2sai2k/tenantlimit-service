# tenantlimit-service

Per-tenant token bucket rate limiting middleware for Go's `net/http`.

A single noisy tenant should not be able to spend a shared capacity budget. This
package keeps one token bucket per tenant key in the process, rejects requests
whose bucket is empty with `429` and `Retry-After`, and evicts idle buckets so
memory stays bounded. It is deliberately dependency free: no Redis, no external
store, no background goroutine started for you.

## Install

```sh
go get github.com/e76u2sai2k/tenantlimit-service
```

## Usage

```go
limiter, err := ratelimit.New(ratelimit.Config{
	Burst:          20,
	Refill:         10,
	RefillInterval: time.Second, // 10 req/s sustained, bursts of 20
	IdleTTL:        5 * time.Minute,
})
if err != nil {
	log.Fatal(err)
}

tenant := func(r *http.Request) string { return r.Header.Get("X-Tenant-Id") }
mux := http.NewServeMux()
mux.Handle("/v1/", ratelimit.Middleware(limiter, tenant)(api))

// Reclaim memory for tenants that stopped calling.
go func() {
	for range time.Tick(time.Minute) {
		log.Printf("evicted %d idle tenant buckets", limiter.Sweep())
	}
}()
```

Limit individual handlers with `limiter.AllowN(key, cost)` when a request is
worth more than one token.

## Layout

| File | Purpose |
| --- | --- |
| `limiter.go` | Config validation, bucket state, refill, `Sweep`, `RetryAfter` |
| `middleware.go` | `http.Handler` wrapper, tenant extraction, 429 response |
| `extract/` | Composable `Header`, `QueryParam` and `Fallback` tenant extractors |

## Operational notes

- Limits are per process. With N replicas a tenant's effective budget is N times
  the configured rate; run `Sweep` on a ticker or the map grows with tenant count.
- A tenant that never appears again is evicted after `IdleTTL`, which defaults to
  10x `RefillInterval`.
- `Retry-After` is rounded up to whole seconds and never below 1.
- Empty tenant keys fall back to the request's remote host, so a missing header
  degrades to per-IP limits rather than no limits.
- `AllowN` rejects `n < 1`, and `New` rejects a `Refill` above `Burst` because the
  surplus would be clipped on every refill.

## Test

```sh
go test ./...
```
