package extract

import (
	"net/http/httptest"
	"testing"
)

func TestHeader(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Tenant-Id", "acme")

	if got := Header("X-Tenant-Id")(req); got != "acme" {
		t.Fatalf("Header = %q, want acme", got)
	}
}

func TestQueryParam(t *testing.T) {
	req := httptest.NewRequest("GET", "/hook?tenant=globex", nil)

	if got := QueryParam("tenant")(req); got != "globex" {
		t.Fatalf("QueryParam = %q, want globex", got)
	}
}

func TestFallback(t *testing.T) {
	req := httptest.NewRequest("GET", "/hook?tenant=globex", nil)
	key := Fallback(Header("X-Tenant-Id"), QueryParam("tenant"))

	if got := key(req); got != "globex" {
		t.Fatalf("Fallback without header = %q, want globex", got)
	}

	req.Header.Set("X-Tenant-Id", "acme")
	if got := key(req); got != "acme" {
		t.Fatalf("Fallback with header = %q, want acme", got)
	}
}
