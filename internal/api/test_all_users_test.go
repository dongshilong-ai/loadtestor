package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"example.com/loadtest/internal/sessiontest"
	"example.com/loadtest/internal/store"
)

func TestTestAllWorkerUsers(t *testing.T) {
	fs := newFakeStore()
	fs.users["u1"] = store.WorkerUser{ID: "u1", Name: "ok-user", Endpoint: "h:1", Protocol: "fix"}
	fs.users["u2"] = store.WorkerUser{ID: "u2", Name: "bad-user", Endpoint: "h:2", Protocol: "bin"}

	prev := runUserTest
	runUserTest = func(_ context.Context, target sessiontest.Target, _ time.Duration) []sessiontest.Step {
		if target.Name == "ok-user" {
			return []sessiontest.Step{{Name: "Connectivity", Status: "ok"}}
		}
		return []sessiontest.Step{{Name: "Connectivity", Status: "fail", Detail: "unreachable"}}
	}
	defer func() { runUserTest = prev }()

	h := NewRouterWithRuns(fs, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/worker-users/test-all", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[testAllUsersResponse](t, rec)
	if got.Total != 2 || got.Passed != 1 || got.Failed != 1 {
		t.Fatalf("summary = %+v", got)
	}
	byName := map[string]userTestResult{}
	for _, res := range got.Results {
		byName[res.Name] = res
	}
	if !byName["ok-user"].OK {
		t.Errorf("ok-user should pass")
	}
	if byName["bad-user"].OK {
		t.Errorf("bad-user should fail")
	}
}

func TestTestAllWorkerUsersEmpty(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)
	rec := do(t, h, http.MethodPost, "/api/v1/worker-users/test-all", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	got := decode[testAllUsersResponse](t, rec)
	if got.Total != 0 || got.Passed != 0 || got.Failed != 0 {
		t.Fatalf("summary = %+v", got)
	}
}
