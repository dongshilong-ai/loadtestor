package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestStaticCacheHeaders(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)

	rec := do(t, h, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("GET / Cache-Control = %q, want no-cache", got)
	}

	body := rec.Body.String()
	start := strings.Index(body, "/assets/")
	if start < 0 {
		t.Fatalf("index.html has no asset bundle: %q", body)
	}
	end := strings.IndexByte(body[start:], '"')
	if end < 0 {
		t.Fatalf("index.html asset path is malformed: %q", body)
	}
	asset := body[start : start+end]

	rec = do(t, h, http.MethodGet, asset, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", asset, rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("GET %s Cache-Control = %q, want immutable", asset, got)
	}
}
