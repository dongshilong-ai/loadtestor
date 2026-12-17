package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestHealthz(t *testing.T) {
	h := NewRouter(newFakeStore())

	rec := do(t, h, http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("GET /healthz content-type = %q, want text/plain", ct)
	}
	if body := rec.Body.String(); body != "ok" {
		t.Fatalf("GET /healthz body = %q, want %q", body, "ok")
	}
}
