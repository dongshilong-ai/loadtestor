package api

import (
	"net/http"
	"strconv"
	"testing"

	"example.com/loadtest/internal/store"
)

func TestCreateRunCreatesSlices(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"sliced","plan_id":"`+mixID+`","target_messages":90,`+
		`"worker_count":3,"rate_per_worker":3,"endpoints":["a:1","b:2"],"seed":5,"username":"alice"}`)
	if got.Run.Username != "alice" {
		t.Fatalf("run username = %q, want alice", got.Run.Username)
	}

	slices := fs.slices[got.Run.ID]
	if len(slices) != 3 {
		t.Fatalf("created %d slices, want 3", len(slices))
	}
	wantEndpoints := []string{"a:1", "b:2", "a:1"}
	wantStarts := []int64{0, 30, 60}
	for i, s := range slices {
		if s.RunID != got.Run.ID {
			t.Errorf("slice %d run_id = %q", i, s.RunID)
		}
		if s.PlanID != mixID {
			t.Errorf("slice %d plan_id = %q, want %q", i, s.PlanID, mixID)
		}
		if s.Username != "alice" {
			t.Errorf("slice %d username = %q", i, s.Username)
		}
		if s.Endpoint != wantEndpoints[i] {
			t.Errorf("slice %d endpoint = %q, want %q", i, s.Endpoint, wantEndpoints[i])
		}
		if s.MessageStart != wantStarts[i] {
			t.Errorf("slice %d message_start = %d, want %d", i, s.MessageStart, wantStarts[i])
		}
		if s.MessageCount != 30 {
			t.Errorf("slice %d message_count = %d, want 30", i, s.MessageCount)
		}
		if s.Rate != 3 {
			t.Errorf("slice %d rate = %v, want 3", i, s.Rate)
		}
		if s.Status != "PENDING" {
			t.Errorf("slice %d status = %q, want PENDING", i, s.Status)
		}
	}
}

func TestCreateRunDefaultsUsername(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, validRunBody())
	if got.Run.Username != "loadtest" {
		t.Fatalf("run username = %q, want loadtest", got.Run.Username)
	}
	slices := fs.slices[got.Run.ID]
	if len(slices) != 2 {
		t.Fatalf("created %d slices, want 2", len(slices))
	}
	for i, s := range slices {
		if s.Username != "loadtest" {
			t.Errorf("slice %d username = %q, want loadtest", i, s.Username)
		}
	}
}

func TestClaimCompleteStatus(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())

	claimPath := "/api/v1/runs/" + created.Run.ID + "/slices/claim"
	rec := do(t, h, http.MethodPost, claimPath, `{"worker_id":"w1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim 1 status = %d, body %s", rec.Code, rec.Body)
	}
	first := decode[store.SliceRecord](t, rec)
	if first.Status != "CLAIMED" || first.ClaimedBy != "w1" || first.Attempts != 1 {
		t.Fatalf("first claim = %+v", first)
	}
	if first.RunID != created.Run.ID || first.PlanID != mixID || first.Username != "loadtest" {
		t.Fatalf("first claim metadata = %+v", first)
	}
	if first.Endpoint != "a:1" || first.MessageStart != 0 || first.MessageCount != 50 || first.Rate != 5 {
		t.Fatalf("first claim payload = %+v", first)
	}

	rec = do(t, h, http.MethodPost, claimPath, `{"worker_id":"w2"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim 2 status = %d, body %s", rec.Code, rec.Body)
	}
	second := decode[store.SliceRecord](t, rec)
	if second.ID == first.ID {
		t.Fatalf("claim 2 returned same slice %d", first.ID)
	}
	if second.Endpoint != "b:2" || second.MessageStart != 50 {
		t.Fatalf("second claim payload = %+v", second)
	}

	rec = do(t, h, http.MethodPost, claimPath, `{"worker_id":"w3"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("claim 3 status = %d, body %s", rec.Code, rec.Body)
	}

	completePath := "/api/v1/runs/" + created.Run.ID + "/slices/"
	rec = do(t, h, http.MethodPost, completePath+strconv.FormatInt(first.ID, 10)+"/complete", `{"status":"DONE"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete 1 status = %d, body %s", rec.Code, rec.Body)
	}
	if got := decode[struct {
		Status string `json:"status"`
	}](t, rec); got.Status != "DONE" {
		t.Fatalf("complete 1 status = %q", got.Status)
	}

	rec = do(t, h, http.MethodPost, completePath+strconv.FormatInt(second.ID, 10)+"/complete", `{"status":"FAILED"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete 2 status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID+"/slices/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[sliceStatusBody](t, rec)
	if got.RunID != created.Run.ID {
		t.Errorf("run_id = %q", got.RunID)
	}
	if got.Total != 2 || got.Pending != 0 || got.Claimed != 0 || got.Done != 1 ||
		got.Failed != 1 || got.Processed != 2 || got.Percent != 100 {
		t.Fatalf("status = %+v", got)
	}
}

type sliceStatusBody struct {
	RunID     string  `json:"run_id"`
	Total     int64   `json:"total"`
	Pending   int64   `json:"pending"`
	Claimed   int64   `json:"claimed"`
	Done      int64   `json:"done"`
	Failed    int64   `json:"failed"`
	Processed int64   `json:"processed"`
	Percent   float64 `json:"percent"`
}

func TestSliceValidationErrors(t *testing.T) {
	fs := newFakeStore()
	fs.runs[runID] = store.RunRecord{ID: runID, Name: "run"}
	h := NewRouterWithRuns(fs, &fakeRunService{})

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		code   int
	}{
		{"claim invalid run id", http.MethodPost, "/api/v1/runs/not-a-uuid/slices/claim", `{"worker_id":"w"}`, http.StatusBadRequest},
		{"claim missing run", http.MethodPost, "/api/v1/runs/" + missingID + "/slices/claim", `{"worker_id":"w"}`, http.StatusNotFound},
		{"claim missing worker", http.MethodPost, "/api/v1/runs/" + runID + "/slices/claim", `{}`, http.StatusBadRequest},
		{"complete invalid run id", http.MethodPost, "/api/v1/runs/not-a-uuid/slices/1/complete", `{"status":"DONE"}`, http.StatusBadRequest},
		{"complete invalid slice id", http.MethodPost, "/api/v1/runs/" + runID + "/slices/abc/complete", `{"status":"DONE"}`, http.StatusBadRequest},
		{"complete invalid status", http.MethodPost, "/api/v1/runs/" + runID + "/slices/1/complete", `{"status":"NOPE"}`, http.StatusBadRequest},
		{"complete missing run", http.MethodPost, "/api/v1/runs/" + missingID + "/slices/1/complete", `{"status":"DONE"}`, http.StatusNotFound},
		{"complete missing slice", http.MethodPost, "/api/v1/runs/" + runID + "/slices/999/complete", `{"status":"DONE"}`, http.StatusNotFound},
		{"status invalid run id", http.MethodGet, "/api/v1/runs/not-a-uuid/slices/status", "", http.StatusBadRequest},
		{"status missing run", http.MethodGet, "/api/v1/runs/" + missingID + "/slices/status", "", http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, tc.method, tc.path, tc.body)
			if rec.Code != tc.code {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tc.code, rec.Body)
			}
		})
	}
}
