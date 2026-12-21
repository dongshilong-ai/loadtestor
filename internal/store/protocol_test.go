package store

import (
	"context"
	"testing"
)

func TestRunProtocolRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM runs WHERE id=$1`, runID)
	})

	run := RunRecord{
		ID: runID, Name: "proto", TargetRate: 5, DurationSec: 10, WorkerCount: 1,
		Endpoints: []string{"a:1"}, Seed: 1, State: "PENDING", Protocol: "bin",
	}
	if err := db.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != "bin" {
		t.Fatalf("protocol = %q, want bin", got.Protocol)
	}

	list, err := db.ListRuns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range list {
		if r.ID == runID {
			found = true
			if r.Protocol != "bin" {
				t.Fatalf("listed protocol = %q, want bin", r.Protocol)
			}
		}
	}
	if !found {
		t.Fatal("run missing from list")
	}
}

func TestSliceProtocolAndRelease(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM run_slices WHERE run_id=$1`, runID)
	})

	if err := db.CreateSlices(ctx, []SliceRecord{
		{RunID: runID, Username: "u", Endpoint: "a:1", MessageStart: 0, MessageCount: 10, Rate: 1, Protocol: "bin"},
	}); err != nil {
		t.Fatal(err)
	}

	claimed, ok, err := db.ClaimSlice(ctx, runID, "w1")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("claim returned no slice")
	}
	if claimed.Protocol != "bin" {
		t.Fatalf("claimed protocol = %q, want bin", claimed.Protocol)
	}

	if err := db.ReleaseSlice(ctx, runID, claimed.ID, "not-owner"); err != ErrNotFound {
		t.Fatalf("release by wrong worker: want ErrNotFound, got %v", err)
	}
	if err := db.ReleaseSlice(ctx, runID, claimed.ID, "w1"); err != nil {
		t.Fatal(err)
	}

	again, ok, err := db.ClaimSlice(ctx, runID, "w2")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("re-claim after release returned no slice")
	}
	if again.ID != claimed.ID || again.ClaimedBy != "w2" || again.Attempts != 2 {
		t.Fatalf("re-claim = %+v", again)
	}
	if again.Protocol != "bin" {
		t.Fatalf("re-claim protocol = %q, want bin", again.Protocol)
	}

	if err := db.ReleaseSlice(ctx, runID, 1<<62, "w2"); err != ErrNotFound {
		t.Fatalf("release missing slice: want ErrNotFound, got %v", err)
	}
}
