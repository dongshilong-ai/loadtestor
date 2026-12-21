package worker

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClaimReturnsSliceThenNilOnNoContent(t *testing.T) {
	var calls int
	var gotWorkerID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/runs/run-1/slices/claim" {
			t.Errorf("path = %s, want claim path", r.URL.Path)
		}
		var body struct {
			WorkerID string `json:"worker_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode claim body: %v", err)
		}
		gotWorkerID = body.WorkerID
		calls++
		if calls == 1 {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":7,"run_id":"run-1","plan_id":"plan-1","username":"alice","endpoint":"FIX","message_start":10,"message_count":5,"rate":2.5,"status":"CLAIMED","attempts":1}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	ctx := context.Background()

	got, err := client.Claim(ctx, "worker-1")
	if err != nil {
		t.Fatalf("Claim error: %v", err)
	}
	if got == nil {
		t.Fatal("Claim = nil, want slice")
	}
	want := Slice{
		ID:           7,
		RunID:        "run-1",
		PlanID:       "plan-1",
		Username:     "alice",
		Endpoint:     "FIX",
		MessageStart: 10,
		MessageCount: 5,
		Rate:         2.5,
		Status:       "CLAIMED",
		Attempts:     1,
	}
	if *got != want {
		t.Errorf("Slice = %#v, want %#v", *got, want)
	}
	if gotWorkerID != "worker-1" {
		t.Errorf("worker_id = %q, want %q", gotWorkerID, "worker-1")
	}

	got, err = client.Claim(ctx, "worker-1")
	if err != nil {
		t.Fatalf("second Claim error: %v", err)
	}
	if got != nil {
		t.Errorf("second Claim = %#v, want nil", got)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestCompletePostsStatus(t *testing.T) {
	var gotMethod, gotPath, gotStatus string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		var body struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode complete body: %v", err)
		}
		gotStatus = body.Status
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"DONE"}`)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if err := client.Complete(context.Background(), 42, "DONE"); err != nil {
		t.Fatalf("Complete error: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if gotPath != "/api/v1/runs/run-1/slices/42/complete" {
		t.Errorf("path = %s, want complete path", gotPath)
	}
	if gotStatus != "DONE" {
		t.Errorf("status = %q, want DONE", gotStatus)
	}
}

func TestClaimNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if _, err := client.Claim(context.Background(), "worker-1"); err == nil {
		t.Error("Claim = nil error, want error")
	}
}

func TestCompleteNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if err := client.Complete(context.Background(), 42, "DONE"); err == nil {
		t.Error("Complete = nil error, want error")
	}
}

func TestClaimUserReturnsCredentialThenNilOnNoContent(t *testing.T) {
	var calls int
	var gotProtocol, gotWorkerID, gotRunID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/worker-users/claim" {
			t.Errorf("path = %s, want claim user path", r.URL.Path)
		}
		var body struct {
			Protocol string `json:"protocol"`
			WorkerID string `json:"worker_id"`
			RunID    string `json:"run_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode claim user body: %v", err)
		}
		gotProtocol = body.Protocol
		gotWorkerID = body.WorkerID
		gotRunID = body.RunID
		calls++
		if calls == 1 {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"u1","name":"alice","endpoint":"fix:1","protocol":"fix","password":"pw","sender_comp_id":"S","target_comp_id":"T"}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	ctx := context.Background()

	got, err := client.ClaimUser(ctx, "fix", "worker-1")
	if err != nil {
		t.Fatalf("ClaimUser error: %v", err)
	}
	want := WorkerCred{
		ID: "u1", Name: "alice", Endpoint: "fix:1", Protocol: "fix",
		Password: "pw", SenderCompID: "S", TargetCompID: "T",
	}
	if got == nil {
		t.Fatal("ClaimUser = nil, want credential")
	}
	if *got != want {
		t.Errorf("ClaimUser = %#v, want %#v", *got, want)
	}
	if gotProtocol != "fix" {
		t.Errorf("protocol = %q, want fix", gotProtocol)
	}
	if gotWorkerID != "worker-1" {
		t.Errorf("worker_id = %q, want worker-1", gotWorkerID)
	}
	if gotRunID != "run-1" {
		t.Errorf("run_id = %q, want run-1", gotRunID)
	}

	got, err = client.ClaimUser(ctx, "fix", "worker-1")
	if err != nil {
		t.Fatalf("second ClaimUser error: %v", err)
	}
	if got != nil {
		t.Errorf("second ClaimUser = %#v, want nil", got)
	}
}

func TestClaimUserNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if _, err := client.ClaimUser(context.Background(), "fix", "worker-1"); err == nil {
		t.Error("ClaimUser = nil error, want error")
	}
}

func TestReleaseUserPostsWorkerID(t *testing.T) {
	var gotPath, gotWorkerID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotPath = r.URL.Path
		var body struct {
			WorkerID string `json:"worker_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode release user body: %v", err)
		}
		gotWorkerID = body.WorkerID
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"AVAILABLE"}`)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if err := client.ReleaseUser(context.Background(), "u1", "worker-1"); err != nil {
		t.Fatalf("ReleaseUser error: %v", err)
	}
	if gotPath != "/api/v1/worker-users/u1/release" {
		t.Errorf("path = %s, want release user path", gotPath)
	}
	if gotWorkerID != "worker-1" {
		t.Errorf("worker_id = %q, want worker-1", gotWorkerID)
	}
}

func TestReleaseUserNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusNotFound)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if err := client.ReleaseUser(context.Background(), "u1", "worker-1"); err == nil {
		t.Error("ReleaseUser = nil error, want error")
	}
}

func TestReleaseSlicePostsWorkerID(t *testing.T) {
	var gotPath, gotWorkerID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotPath = r.URL.Path
		var body struct {
			WorkerID string `json:"worker_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode release slice body: %v", err)
		}
		gotWorkerID = body.WorkerID
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"PENDING"}`)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if err := client.ReleaseSlice(context.Background(), "run-1", 7, "worker-1"); err != nil {
		t.Fatalf("ReleaseSlice error: %v", err)
	}
	if gotPath != "/api/v1/runs/run-1/slices/7/release" {
		t.Errorf("path = %s, want release slice path", gotPath)
	}
	if gotWorkerID != "worker-1" {
		t.Errorf("worker_id = %q, want worker-1", gotWorkerID)
	}
}

func TestReleaseSliceNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusConflict)
	}))
	defer server.Close()

	client := &ClaimClient{BaseURL: server.URL, RunID: "run-1", HTTP: server.Client()}
	if err := client.ReleaseSlice(context.Background(), "run-1", 7, "worker-1"); err == nil {
		t.Error("ReleaseSlice = nil error, want error")
	}
}
