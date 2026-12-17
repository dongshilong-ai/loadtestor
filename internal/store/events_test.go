package store

import (
	"context"
	"testing"
	"time"
)

func TestEventsAddAndList(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM run_events WHERE run_id=$1`, runID)
	})

	base := time.Now().UTC().Truncate(time.Microsecond)
	events := []EventRecord{
		{RunID: runID, ShardID: 0, TS: base.Add(-2 * time.Second), Level: "info", Message: "first"},
		{RunID: runID, ShardID: 1, TS: base.Add(-1 * time.Second), Level: "warn", Message: "second"},
		{RunID: runID, ShardID: 2, TS: base, Level: "error", Message: "third"},
	}
	for _, e := range events {
		if err := db.AddEvent(ctx, e); err != nil {
			t.Fatalf("AddEvent(%q): %v", e.Message, err)
		}
	}

	got, err := db.ListEvents(ctx, runID, 0)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(got), got)
	}
	for i, want := range []string{"third", "second", "first"} {
		if got[i].Message != want {
			t.Fatalf("event %d message = %q, want %q", i, got[i].Message, want)
		}
	}
	if !got[2].TS.Equal(events[0].TS) {
		t.Fatalf("oldest ts = %v, want %v", got[2].TS, events[0].TS)
	}
	if got[0].RunID != runID || got[0].Level != "error" || got[0].ShardID != 2 {
		t.Fatalf("newest event = %+v", got[0])
	}

	limited, err := db.ListEvents(ctx, runID, 2)
	if err != nil {
		t.Fatalf("ListEvents limit: %v", err)
	}
	if len(limited) != 2 || limited[0].Message != "third" || limited[1].Message != "second" {
		t.Fatalf("limited = %+v, want [third second]", limited)
	}
}
