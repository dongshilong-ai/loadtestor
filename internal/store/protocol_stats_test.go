package store

import (
	"context"
	"testing"
)

func TestProtocolStatsUpsertList(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM run_protocol_stats WHERE run_id=$1`, runID)
	})

	if list, err := db.ListProtocolStats(ctx, runID); err != nil {
		t.Fatalf("list empty: %v", err)
	} else if len(list) != 0 {
		t.Fatalf("list empty: got %d rows", len(list))
	}

	fix := ProtocolStats{
		RunID: runID, Protocol: "FIX", Messages: 10,
		MeanMS: 1.5, MinMS: 1, MaxMS: 2,
		P50MS: 1.1, P80MS: 1.2, P90MS: 1.3, P99MS: 1.4,
	}
	bin := ProtocolStats{
		RunID: runID, Protocol: "BIN", Messages: 20,
		MeanMS: 2.5, MinMS: 2, MaxMS: 3,
		P50MS: 2.1, P80MS: 2.2, P90MS: 2.3, P99MS: 2.4,
	}
	for _, s := range []ProtocolStats{fix, bin} {
		if err := db.UpsertProtocolStats(ctx, s); err != nil {
			t.Fatal(err)
		}
	}

	list, err := db.ListProtocolStats(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list: got %d rows, want 2: %+v", len(list), list)
	}
	byProto := map[string]ProtocolStats{}
	for _, s := range list {
		byProto[s.Protocol] = s
	}
	if got := byProto["FIX"]; got != fix {
		t.Fatalf("FIX mismatch:\n got %+v\nwant %+v", got, fix)
	}
	if got := byProto["BIN"]; got != bin {
		t.Fatalf("BIN mismatch:\n got %+v\nwant %+v", got, bin)
	}

	fix.Messages = 30
	fix.MeanMS = 3.5
	fix.P99MS = 3.4
	if err := db.UpsertProtocolStats(ctx, fix); err != nil {
		t.Fatal(err)
	}
	list, err = db.ListProtocolStats(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	byProto = map[string]ProtocolStats{}
	for _, s := range list {
		byProto[s.Protocol] = s
	}
	if len(list) != 2 {
		t.Fatalf("after upsert: got %d rows, want 2", len(list))
	}
	if got := byProto["FIX"]; got != fix {
		t.Fatalf("FIX upsert mismatch:\n got %+v\nwant %+v", got, fix)
	}
	if got := byProto["BIN"]; got != bin {
		t.Fatalf("BIN changed by FIX upsert:\n got %+v\nwant %+v", got, bin)
	}
}
