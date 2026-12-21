package store

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set")
	}
	db, err := Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Pool.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db
}

func randomUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func TestCreateAndGetTemplate(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	tmpl := TemplateRecord{ID: randomUUID(t), Name: "n", Protocol: "fix", Body: "35=D"}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM templates WHERE id=$1`, tmpl.ID)
	})
	if err := db.CreateTemplate(ctx, tmpl); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetTemplate(ctx, tmpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "n" {
		t.Fatalf("got %q", got.Name)
	}
	if got.Protocol != "fix" || got.Body != "35=D" {
		t.Fatalf("unexpected template: %+v", got)
	}
}

func TestGetTemplateNotFound(t *testing.T) {
	db := newTestDB(t)
	_, err := db.GetTemplate(context.Background(), randomUUID(t))
	if err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestGetRunNotFound(t *testing.T) {
	db := newTestDB(t)
	_, err := db.GetRun(context.Background(), randomUUID(t))
	if err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestUpdateRunStateNotFound(t *testing.T) {
	db := newTestDB(t)
	err := db.UpdateRunState(context.Background(), randomUUID(t), "RUNNING")
	if err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestRunRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	run := RunRecord{
		ID:          randomUUID(t),
		Name:        "run",
		MixID:       "",
		Username:    "alice",
		TargetRate:  12.5,
		DurationSec: 60,
		WorkerCount: 3,
		Endpoints:   []string{"a:1", "b:2"},
		Seed:        42,
		State:       "PENDING",
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM runs WHERE id=$1`, run.ID)
	})
	if err := db.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, run) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, run)
	}
	if err := db.UpdateRunState(ctx, run.ID, "RUNNING"); err != nil {
		t.Fatal(err)
	}
	got, err = db.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "RUNNING" {
		t.Fatalf("state=%q", got.State)
	}
}

func TestShardsRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM runs WHERE id=$1`, runID)
	})
	run := RunRecord{ID: runID, Name: "run", TargetRate: 10, DurationSec: 60, WorkerCount: 2, Endpoints: []string{}, Seed: 1, State: "PENDING"}
	if err := db.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	want := []ShardRecord{
		{RunID: runID, ShardID: 0, StartIndex: 0, Count: 100, Rate: 10, State: "PENDING", WorkerPod: "pod-0", Protocol: "fix"},
		{RunID: runID, ShardID: 1, StartIndex: 100, Count: 50, Rate: 5, State: "RUNNING", WorkerPod: "", Protocol: "bin"},
	}
	if err := db.InsertShards(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err := db.ListShards(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, want)
	}
}

func TestUpsertAggIntervals(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM agg_interval WHERE run_id=$1`, runID)
	})
	start := time.Now().UTC().Truncate(time.Microsecond)
	initial := []AggInterval{
		{
			RunID: runID, IntervalStart: start, Instrument: "AAAA", ShardID: 0,
			Sent: 10, Acked: 9, Traded: 8, Errors: 1,
			AckP50: 100, AckP90: 200, AckP95: 300, AckP99: 400, AckMax: 500,
			TradeP50: 110, TradeP95: 310, TradeP99: 410,
		},
		{
			RunID: runID, IntervalStart: start.Add(time.Second), Instrument: "BBBB", ShardID: 1,
			Sent: 20, Acked: 19, Traded: 18, Errors: 2,
			AckP50: 101, AckP90: 201, AckP95: 301, AckP99: 401, AckMax: 501,
			TradeP50: 111, TradeP95: 311, TradeP99: 411,
		},
	}
	if err := db.UpsertAggIntervals(ctx, initial); err != nil {
		t.Fatal(err)
	}
	want := []AggInterval{
		{
			RunID: runID, IntervalStart: start, Instrument: "AAAA", ShardID: 0,
			Sent: 110, Acked: 109, Traded: 108, Errors: 11,
			AckP50: 1100, AckP90: 1200, AckP95: 1300, AckP99: 1400, AckMax: 1500,
			TradeP50: 1110, TradeP95: 1310, TradeP99: 1410,
		},
		{
			RunID: runID, IntervalStart: start.Add(time.Second), Instrument: "BBBB", ShardID: 1,
			Sent: 120, Acked: 119, Traded: 118, Errors: 12,
			AckP50: 1101, AckP90: 1201, AckP95: 1301, AckP99: 1401, AckMax: 1501,
			TradeP50: 1111, TradeP95: 1311, TradeP99: 1411,
		},
	}
	if err := db.UpsertAggIntervals(ctx, want); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Pool.Query(ctx, `
		SELECT instrument, interval_start, shard_id, sent, acked, traded, errors,
		       ack_p50, ack_p90, ack_p95, ack_p99, ack_max,
		       trade_p50, trade_p95, trade_p99
		FROM agg_interval WHERE run_id=$1 ORDER BY interval_start, instrument`, runID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []AggInterval
	for rows.Next() {
		var a AggInterval
		a.RunID = runID
		if err := rows.Scan(&a.Instrument, &a.IntervalStart, &a.ShardID, &a.Sent, &a.Acked,
			&a.Traded, &a.Errors, &a.AckP50, &a.AckP90, &a.AckP95, &a.AckP99, &a.AckMax,
			&a.TradeP50, &a.TradeP95, &a.TradeP99); err != nil {
			t.Fatal(err)
		}
		got = append(got, a)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if !got[i].IntervalStart.Equal(want[i].IntervalStart) {
			t.Fatalf("row %d interval_start: got %v want %v", i, got[i].IntervalStart, want[i].IntervalStart)
		}
		got[i].IntervalStart = want[i].IntervalStart
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("row %d mismatch:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestListRunsOrderedByCreatedAtDesc(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	older := RunRecord{
		ID: randomUUID(t), Name: "older", TargetRate: 5, DurationSec: 10,
		WorkerCount: 1, Endpoints: []string{"a:1"}, Seed: 1, State: "PENDING",
	}
	newer := RunRecord{
		ID: randomUUID(t), Name: "newer", TargetRate: 7, DurationSec: 20,
		WorkerCount: 2, Endpoints: []string{"b:2"}, Seed: 2, State: "PENDING",
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(),
			`DELETE FROM runs WHERE id=ANY($1)`, []string{older.ID, newer.ID})
	})
	if err := db.CreateRun(ctx, older); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateRun(ctx, newer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx,
		`UPDATE runs SET created_at=$2 WHERE id=$1`, older.ID, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx,
		`UPDATE runs SET created_at=$2 WHERE id=$1`, newer.ID, time.Now()); err != nil {
		t.Fatal(err)
	}

	list, err := db.ListRuns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	olderIdx, newerIdx := -1, -1
	for i, r := range list {
		switch r.ID {
		case older.ID:
			olderIdx = i
			if !reflect.DeepEqual(r, older) {
				t.Fatalf("older mismatch:\n got %+v\nwant %+v", r, older)
			}
		case newer.ID:
			newerIdx = i
			if !reflect.DeepEqual(r, newer) {
				t.Fatalf("newer mismatch:\n got %+v\nwant %+v", r, newer)
			}
		}
	}
	if olderIdx < 0 || newerIdx < 0 {
		t.Fatalf("missing runs: older=%d newer=%d", olderIdx, newerIdx)
	}
	if newerIdx > olderIdx {
		t.Fatalf("order wrong: newer at %d, older at %d", newerIdx, olderIdx)
	}
}
