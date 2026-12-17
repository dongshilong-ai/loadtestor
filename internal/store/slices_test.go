package store

import (
	"context"
	"math"
	"testing"
)

func TestSliceClaimCompleteStatus(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	planID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM run_slices WHERE run_id=$1`, runID)
	})

	slices := []SliceRecord{
		{RunID: runID, PlanID: planID, Username: "alice", Endpoint: "a:1", MessageStart: 0, MessageCount: 10, Rate: 5},
		{RunID: runID, PlanID: planID, Username: "alice", Endpoint: "b:2", MessageStart: 10, MessageCount: 10, Rate: 5},
		{RunID: runID, PlanID: planID, Username: "alice", Endpoint: "c:3", MessageStart: 20, MessageCount: 10, Rate: 5},
	}
	if err := db.CreateSlices(ctx, slices); err != nil {
		t.Fatal(err)
	}

	seen := map[int64]bool{}
	var first SliceRecord
	for i, worker := range []string{"w1", "w2", "w3"} {
		got, ok, err := db.ClaimSlice(ctx, runID, worker)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("claim %d by %s: no slice", i, worker)
		}
		if seen[got.ID] {
			t.Fatalf("slice %d claimed twice", got.ID)
		}
		seen[got.ID] = true
		if got.Status != "CLAIMED" || got.ClaimedBy != worker || got.Attempts != 1 {
			t.Fatalf("claim %d = %+v", i, got)
		}
		if got.RunID != runID || got.PlanID != planID || got.Username != "alice" {
			t.Fatalf("claim %d metadata = %+v", i, got)
		}
		if got.MessageCount != 10 || got.Rate != 5 {
			t.Fatalf("claim %d payload = %+v", i, got)
		}
		if i == 0 {
			first = got
		}
	}
	if len(seen) != 3 {
		t.Fatalf("claimed %d distinct slices, want 3", len(seen))
	}

	if _, ok, err := db.ClaimSlice(ctx, runID, "w4"); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("fourth claim returned a slice")
	}

	if err := db.CompleteSlice(ctx, runID, first.ID, "DONE"); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteSlice(ctx, runID, first.ID, "NOPE"); err == nil {
		t.Fatal("CompleteSlice accepted invalid status")
	}
	if err := db.CompleteSlice(ctx, runID, 1<<62, "DONE"); err != ErrNotFound {
		t.Fatalf("missing slice: want ErrNotFound, got %v", err)
	}

	status, err := db.SliceStatus(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if status.Total != 3 || status.Pending != 0 || status.Claimed != 2 || status.Done != 1 ||
		status.Failed != 0 || status.Processed != 1 {
		t.Fatalf("status = %+v", status)
	}
	if math.Abs(status.Percent-100.0/3) > 1e-9 {
		t.Fatalf("percent = %v, want %v", status.Percent, 100.0/3)
	}
}
