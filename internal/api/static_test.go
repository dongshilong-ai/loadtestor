package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestStaticIndex(t *testing.T) {
	h := NewRouter(newFakeStore())

	rec := do(t, h, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("GET / content-type = %q, want text/html", ct)
	}
	if !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("GET / did not return index.html, body %q", rec.Body.String())
	}
}

func TestStaticAppJS(t *testing.T) {
	h := NewRouter(newFakeStore())

	rec := do(t, h, http.MethodGet, "/app.js", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /app.js status = %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("GET /app.js content-type = %q, want a JS type", ct)
	}
}

func TestStaticAPIRoutesStillWork(t *testing.T) {
	h := NewRouter(newFakeStore())

	rec := do(t, h, http.MethodGet, "/api/v1/templates", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/templates status = %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("API content-type = %q, want application/json", ct)
	}
}
