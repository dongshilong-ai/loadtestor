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

func TestStaticRunsUI(t *testing.T) {
	h := NewRouter(newFakeStore())

	index := do(t, h, http.MethodGet, "/", "")
	if index.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, body %s", index.Code, index.Body)
	}
	html := index.Body.String()
	if !strings.Contains(html, `id="runs"`) {
		t.Fatalf("index is missing the Runs section: %q", html)
	}
	if !strings.Contains(html, ">Runs<") {
		t.Fatalf("index is missing the Runs nav/label: %q", html)
	}

	js := do(t, h, http.MethodGet, "/app.js", "")
	if js.Code != http.StatusOK {
		t.Fatalf("GET /app.js status = %d, body %s", js.Code, js.Body)
	}
	script := js.Body.String()
	for _, want := range []string{"/api/v1/runs/plan", "/api/v1/runs"} {
		if !strings.Contains(script, want) {
			t.Fatalf("app.js is missing %q", want)
		}
	}
}

func TestStaticEventsUI(t *testing.T) {
	h := NewRouter(newFakeStore())

	index := do(t, h, http.MethodGet, "/", "")
	if index.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, body %s", index.Code, index.Body)
	}
	html := index.Body.String()
	if !strings.Contains(html, "Events") {
		t.Fatalf("index is missing the Events panel: %q", html)
	}
	if !strings.Contains(html, `id="events-list"`) {
		t.Fatalf("index is missing the events list container: %q", html)
	}

	js := do(t, h, http.MethodGet, "/app.js", "")
	if js.Code != http.StatusOK {
		t.Fatalf("GET /app.js status = %d, body %s", js.Code, js.Body)
	}
	script := js.Body.String()
	if !strings.Contains(script, "/events") {
		t.Fatalf("app.js does not fetch run events")
	}
	if !strings.Contains(script, "no events yet") {
		t.Fatalf("app.js is missing the empty-events message")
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
