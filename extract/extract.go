// Package extract provides tenant key extractors for the middleware in
// github.com/e76u2sai2k/tenantlimit-service.
//
// Extractors are plain functions so callers can compose them with Fallback and
// keep the header names in one place.
package extract

import "net/http"

// Header reads the tenant key from header name.
func Header(name string) func(*http.Request) string {
	return func(r *http.Request) string { return r.Header.Get(name) }
}

// QueryParam reads the tenant key from query parameter name, which is useful
// for webhooks where the caller cannot set headers.
func QueryParam(name string) func(*http.Request) string {
	return func(r *http.Request) string { return r.URL.Query().Get(name) }
}

// Fallback tries first, then second when first returns an empty key. The
// middleware still falls back to the remote host when both are empty.
func Fallback(first, second func(*http.Request) string) func(*http.Request) string {
	return func(r *http.Request) string {
		if key := first(r); key != "" {
			return key
		}
		return second(r)
	}
}
