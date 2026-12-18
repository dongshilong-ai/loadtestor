package api

import (
	"net/http"
	"testing"

	"example.com/loadtest/internal/store"
)

func TestCreateRunProtocolDefaultsToFix(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, validRunBody())
	if got.Run.Protocol != "fix" {
		t.Fatalf("run protocol = %q, want fix", got.Run.Protocol)
	}
	for _, s := range fs.slices[got.Run.ID] {
		if s.Protocol != "fix" {
			t.Fatalf("slice protocol = %q, want fix", s.Protocol)
		}
	}
}

func TestCreateRunProtocolNormalized(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"bin","plan_id":"`+mixID+`","target_messages":100,`+
		`"worker_count":2,"rate_per_worker":5,"endpoints":["a:1"],"protocol":"lme"}`)
	if got.Run.Protocol != "bin" {
		t.Fatalf("run protocol = %q, want bin", got.Run.Protocol)
	}
	slices := fs.slices[got.Run.ID]
	if len(slices) != 2 {
		t.Fatalf("got %d slices, want 2", len(slices))
	}
	for _, s := range slices {
		if s.Protocol != "bin" {
			t.Fatalf("slice protocol = %q, want bin", s.Protocol)
		}
	}
}

func TestCreateRunInvalidProtocol(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	rec := do(t, h, http.MethodPost, "/api/v1/runs",
		`{"name":"bad","plan_id":"`+mixID+`","target_messages":100,"worker_count":1,`+
			`"rate_per_worker":5,"endpoints":["a:1"],"protocol":"xml"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestReleaseSliceEndpoint(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())

	claimPath := "/api/v1/runs/" + created.Run.ID + "/slices/claim"
	rec := do(t, h, http.MethodPost, claimPath, `{"worker_id":"w1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim status = %d, body %s", rec.Code, rec.Body)
	}
	claimed := decode[store.SliceRecord](t, rec)

	releasePath := "/api/v1/runs/" + created.Run.ID + "/slices/" +
		itoa64(claimed.ID) + "/release"
	if rec := do(t, h, http.MethodPost, releasePath, `{"worker_id":"intruder"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("release by wrong worker status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, releasePath, `{"worker_id":"w1"}`); rec.Code != http.StatusOK {
		t.Fatalf("release status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodPost, claimPath, `{"worker_id":"w2"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-claim status = %d, body %s", rec.Code, rec.Body)
	}
	again := decode[store.SliceRecord](t, rec)
	if again.ID != claimed.ID || again.ClaimedBy != "w2" {
		t.Fatalf("re-claim = %+v", again)
	}

	if rec := do(t, h, http.MethodPost,
		"/api/v1/runs/"+created.Run.ID+"/slices/999/release", `{"worker_id":"w2"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("release missing slice status = %d, body %s", rec.Code, rec.Body)
	}
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}
