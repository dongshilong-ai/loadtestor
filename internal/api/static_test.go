package api

import (
	"io/fs"
	"net/http"
	"strings"
	"testing"

	"example.com/loadtest/web"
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
	if !strings.Contains(rec.Body.String(), `id="root"`) {
		t.Fatalf("GET / did not return the React entry point, body %q", rec.Body.String())
	}
}

func TestStaticAssets(t *testing.T) {
	matches, err := fs.Glob(web.FS(), "assets/*.js")
	if err != nil {
		t.Fatalf("glob assets: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("no built JS assets found under assets/*.js")
	}

	h := NewRouter(newFakeStore())
	var combined strings.Builder
	for _, path := range matches {
		rec := do(t, h, http.MethodGet, "/"+path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /%s status = %d, body %s", path, rec.Code, rec.Body)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
			t.Fatalf("GET /%s content-type = %q, want a JS type", path, ct)
		}
		body, err := fs.ReadFile(web.FS(), path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		combined.Write(body)
	}

	for _, want := range []string{"/api/v1/templates/", "/api/v1/plans", "/api/v1/runs/"} {
		if !strings.Contains(combined.String(), want) {
			t.Fatalf("built UI bundle is missing %q", want)
		}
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
