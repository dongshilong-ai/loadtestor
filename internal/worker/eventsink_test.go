package worker

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testSinkRunID = "66666666-6666-4666-8666-666666666666"

type capturedEvent struct {
	method      string
	path        string
	contentType string
	body        map[string]any
}

func TestHTTPEventSinkPosts(t *testing.T) {
	got := make(chan capturedEvent, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got <- capturedEvent{
			method:      r.Method,
			path:        r.URL.Path,
			contentType: r.Header.Get("Content-Type"),
			body:        body,
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	sink := HTTPEventSink(srv.URL, testSinkRunID, 7)
	sink("warn", "slow ack")

	select {
	case c := <-got:
		if c.method != http.MethodPost {
			t.Fatalf("method = %q, want POST", c.method)
		}
		if want := "/api/v1/runs/" + testSinkRunID + "/events"; c.path != want {
			t.Fatalf("path = %q, want %q", c.path, want)
		}
		if c.contentType != "application/json" {
			t.Fatalf("content-type = %q, want application/json", c.contentType)
		}
		if c.body["shard_id"] != float64(7) {
			t.Fatalf("shard_id = %v, want 7", c.body["shard_id"])
		}
		if c.body["level"] != "warn" || c.body["message"] != "slow ack" {
			t.Fatalf("body = %+v", c.body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("sink did not post an event")
	}
}

func TestHTTPEventSinkSwallowsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	sink := HTTPEventSink(srv.URL, testSinkRunID, 0)
	sink("error", "boom")
}

func TestHTTPEventSinkSwallowsConnectionError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	sink := HTTPEventSink(url, testSinkRunID, 0)
	sink("error", "boom")
}

func TestHTTPEventSinkReturnsPromptly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	sink := HTTPEventSink(url, testSinkRunID, 0)
	done := make(chan struct{})
	go func() {
		sink("info", "x")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("sink did not return")
	}
}
