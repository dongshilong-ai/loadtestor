package store

import (
	"context"
	"math"
	"testing"

	"example.com/loadtest/internal/model"
)

func TestMixRatePerWorkerRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	mix := MixRecord{
		ID:            randomUUID(t),
		Name:          "rated",
		RatePerWorker: 750,
		Items:         []model.MixItem{{TemplateID: randomUUID(t), Weight: 1}},
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM mixes WHERE id=$1`, mix.ID)
	})
	if err := db.CreateMix(ctx, mix); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetMix(ctx, mix.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatePerWorker != 750 {
		t.Fatalf("rate_per_worker = %v, want 750", got.RatePerWorker)
	}

	mix.RatePerWorker = 300
	if err := db.UpdateMix(ctx, mix); err != nil {
		t.Fatal(err)
	}
	got, err = db.GetMix(ctx, mix.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.RatePerWorker != 300 {
		t.Fatalf("rate_per_worker after update = %v, want 300", got.RatePerWorker)
	}
}

func TestRunRatePerWorkerRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	run := RunRecord{
		ID:             randomUUID(t),
		Name:           "rated",
		TargetMessages: 100000,
		TargetRate:     1000,
		DurationSec:    100,
		RatePerWorker:  250,
		WorkerCount:    4,
		Endpoints:      []string{"a:1"},
		Seed:           7,
		State:          "PENDING",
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
	if got.RatePerWorker != 250 {
		t.Fatalf("get rate_per_worker = %v, want 250", got.RatePerWorker)
	}

	list, err := db.ListRuns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range list {
		if r.ID == run.ID {
			found = true
			if r.RatePerWorker != 250 {
				t.Fatalf("list rate_per_worker = %v, want 250", r.RatePerWorker)
			}
		}
	}
	if !found {
		t.Fatal("created run missing from list")
	}
}

func TestRunTargetMessagesAndTimestamps(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	run := RunRecord{
		ID:             randomUUID(t),
		Name:           "counted",
		TargetMessages: 100000,
		TargetRate:     2000,
		DurationSec:    50,
		WorkerCount:    4,
		Endpoints:      []string{"a:1"},
		Seed:           3,
		State:          "PENDING",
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
	if got.TargetMessages != 100000 {
		t.Fatalf("target_messages = %d, want 100000", got.TargetMessages)
	}
	if got.StartedAt != nil || got.FinishedAt != nil {
		t.Fatalf("timestamps should start nil: started=%v finished=%v", got.StartedAt, got.FinishedAt)
	}

	if err := db.UpdateRunState(ctx, run.ID, "RUNNING"); err != nil {
		t.Fatal(err)
	}
	running, err := db.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if running.StartedAt == nil {
		t.Fatal("started_at not set on RUNNING")
	}
	if running.FinishedAt != nil {
		t.Fatalf("finished_at set too early: %v", running.FinishedAt)
	}
	started := *running.StartedAt

	if err := db.UpdateRunState(ctx, run.ID, "COMPLETED"); err != nil {
		t.Fatal(err)
	}
	done, err := db.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.FinishedAt == nil {
		t.Fatal("finished_at not set on COMPLETED")
	}
	if done.StartedAt == nil || !done.StartedAt.Equal(started) {
		t.Fatalf("started_at changed: got %v want %v", done.StartedAt, started)
	}
	if done.FinishedAt.Before(started) {
		t.Fatalf("finished_at %v before started_at %v", done.FinishedAt, started)
	}
}

func TestRunStatsUpsertGet(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM run_stats WHERE run_id=$1`, runID)
	})

	if _, err := db.GetRunStats(ctx, runID); err != ErrNotFound {
		t.Fatalf("get missing: want ErrNotFound, got %v", err)
	}

	first := RunStats{
		RunID: runID, Messages: 10,
		MeanMS: 1.5, MinMS: 1, MaxMS: 2,
		P50MS: 1.1, P80MS: 1.2, P90MS: 1.3, P99MS: 1.4,
	}
	if err := db.UpsertRunStats(ctx, first); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetRunStats(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if !statsEqual(got, first) {
		t.Fatalf("get mismatch:\n got %+v\nwant %+v", got, first)
	}

	second := RunStats{
		RunID: runID, Messages: 20,
		MeanMS: 2.5, MinMS: 2, MaxMS: 3,
		P50MS: 2.1, P80MS: 2.2, P90MS: 2.3, P99MS: 2.4,
	}
	if err := db.UpsertRunStats(ctx, second); err != nil {
		t.Fatal(err)
	}
	got, err = db.GetRunStats(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if !statsEqual(got, second) {
		t.Fatalf("upsert mismatch:\n got %+v\nwant %+v", got, second)
	}
}

func statsEqual(a, b RunStats) bool {
	return a.RunID == b.RunID && a.Messages == b.Messages &&
		math.Abs(a.MeanMS-b.MeanMS) < 1e-9 && math.Abs(a.MinMS-b.MinMS) < 1e-9 &&
		math.Abs(a.MaxMS-b.MaxMS) < 1e-9 && math.Abs(a.P50MS-b.P50MS) < 1e-9 &&
		math.Abs(a.P80MS-b.P80MS) < 1e-9 && math.Abs(a.P90MS-b.P90MS) < 1e-9 &&
		math.Abs(a.P99MS-b.P99MS) < 1e-9
}
