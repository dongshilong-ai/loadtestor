package api

import (
	"context"
	"net/http"
	"sort"
	"testing"
	"time"

	"example.com/loadtest/internal/store"
)

func (f *fakeStore) AddEvent(_ context.Context, e store.EventRecord) error {
	if e.ID == 0 {
		f.eventSeq++
		e.ID = f.eventSeq
	}
	f.events[e.RunID] = append(f.events[e.RunID], e)
	return nil
}

func (f *fakeStore) ListEvents(_ context.Context, runID string, limit int) ([]store.EventRecord, error) {
	out := append([]store.EventRecord(nil), f.events[runID]...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TS.Equal(out[j].TS) {
			return out[i].ID > out[j].ID
		}
		return out[i].TS.After(out[j].TS)
	})
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func TestCreateRunEvent(t *testing.T) {
	fs := newFakeStore()
	fs.runs[runID] = store.RunRecord{ID: runID, Name: "r"}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/"+runID+"/events",
		`{"shard_id":2,"level":"warn","message":"slow ack"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[store.EventRecord](t, rec)
	if got.Level != "warn" || got.Message != "slow ack" || got.ShardID != 2 {
		t.Fatalf("event = %+v", got)
	}
	if got.RunID != runID {
		t.Fatalf("event run_id = %q, want %q", got.RunID, runID)
	}
	persisted := fs.events[runID]
	if len(persisted) != 1 || persisted[0].Message != "slow ack" {
		t.Fatalf("persisted = %+v", persisted)
	}
}

func TestCreateRunEventValidation(t *testing.T) {
	fs := newFakeStore()
	fs.runs[runID] = store.RunRecord{ID: runID, Name: "r"}
	h := NewRouter(fs)

	for _, body := range []string{
		`{"level":"debug","message":"x"}`,
		`{"level":"info"}`,
		`{"level":"info","message":"   "}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/runs/"+runID+"/events", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
	if len(fs.events[runID]) != 0 {
		t.Fatalf("persisted %d events, want 0", len(fs.events[runID]))
	}
}

func TestCreateRunEventErrors(t *testing.T) {
	h := NewRouter(newFakeStore())

	if rec := do(t, h, http.MethodPost, "/api/v1/runs/"+missingID+"/events",
		`{"level":"info","message":"x"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("missing run status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/runs/not-a-uuid/events",
		`{"level":"info","message":"x"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestListRunEvents(t *testing.T) {
	fs := newFakeStore()
	fs.runs[runID] = store.RunRecord{ID: runID, Name: "r"}
	base := time.Now().UTC()
	fs.events[runID] = []store.EventRecord{
		{ID: 1, RunID: runID, TS: base.Add(-2 * time.Second), Level: "info", Message: "oldest"},
		{ID: 2, RunID: runID, TS: base.Add(-1 * time.Second), Level: "warn", Message: "middle"},
		{ID: 3, RunID: runID, TS: base, Level: "error", Message: "newest"},
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodGet, "/api/v1/runs/"+runID+"/events?limit=2", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[[]store.EventRecord](t, rec)
	if len(got) != 2 || got[0].Message != "newest" || got[1].Message != "middle" {
		t.Fatalf("events = %+v, want [newest middle]", got)
	}
}

func TestListRunEventsErrors(t *testing.T) {
	h := NewRouter(newFakeStore())

	if rec := do(t, h, http.MethodGet, "/api/v1/runs/"+missingID+"/events", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing run status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/runs/not-a-uuid/events", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, body %s", rec.Code, rec.Body)
	}
}
