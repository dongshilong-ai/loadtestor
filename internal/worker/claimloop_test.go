package worker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type completeCall struct {
	sliceID int64
	status  string
}

type fakeClaimer struct {
	slices     []*Slice
	index      int
	errs       []error
	alwaysErr  error
	claimCalls int
	workerIDs  []string
	completes  []completeCall
}

func (f *fakeClaimer) Claim(_ context.Context, workerID string) (*Slice, error) {
	f.claimCalls++
	f.workerIDs = append(f.workerIDs, workerID)
	if f.alwaysErr != nil {
		return nil, f.alwaysErr
	}
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		return nil, err
	}
	if f.index >= len(f.slices) {
		return nil, nil
	}
	s := f.slices[f.index]
	f.index++
	return s, nil
}

func (f *fakeClaimer) Complete(_ context.Context, sliceID int64, status string) error {
	f.completes = append(f.completes, completeCall{sliceID: sliceID, status: status})
	return nil
}

type fakeProcessor struct {
	processed []Slice
	failIDs   map[int64]error
}

func (f *fakeProcessor) Process(_ context.Context, s Slice) error {
	f.processed = append(f.processed, s)
	if err, ok := f.failIDs[s.ID]; ok {
		return err
	}
	return nil
}

func noSleep(context.Context, time.Duration) error { return nil }

func TestRunnerProcessesUntilNoSlices(t *testing.T) {
	s1 := Slice{ID: 1, PlanID: "p1", Username: "alice", Endpoint: "FIX", MessageStart: 0, MessageCount: 10}
	s2 := Slice{ID: 2, PlanID: "p2", Username: "bob", Endpoint: "LME", MessageStart: 10, MessageCount: 5}
	claimer := &fakeClaimer{slices: []*Slice{&s1, &s2}}
	proc := &fakeProcessor{}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: proc, Sleep: noSleep}

	processed, err := runner.Run(context.Background())
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if processed != 2 {
		t.Errorf("processed = %d, want 2", processed)
	}
	if claimer.claimCalls != 3 {
		t.Errorf("claim calls = %d, want 3 (2 slices + empty)", claimer.claimCalls)
	}
	if len(proc.processed) != 2 {
		t.Fatalf("processed slices = %d, want 2", len(proc.processed))
	}
	if proc.processed[0] != s1 || proc.processed[1] != s2 {
		t.Errorf("processed slices = %#v, want [%#v %#v]", proc.processed, s1, s2)
	}
	wantCompletes := []completeCall{{sliceID: 1, status: "DONE"}, {sliceID: 2, status: "DONE"}}
	if len(claimer.completes) != len(wantCompletes) {
		t.Fatalf("completes = %#v, want %#v", claimer.completes, wantCompletes)
	}
	for i, want := range wantCompletes {
		if claimer.completes[i] != want {
			t.Errorf("complete[%d] = %#v, want %#v", i, claimer.completes[i], want)
		}
	}
	for _, id := range claimer.workerIDs {
		if id != "worker-1" {
			t.Errorf("claimed with worker_id %q, want worker-1", id)
		}
	}
}

func TestRunnerMarksFailedAndContinuesOnProcessorError(t *testing.T) {
	s1 := Slice{ID: 1}
	s2 := Slice{ID: 2}
	claimer := &fakeClaimer{slices: []*Slice{&s1, &s2}}
	proc := &fakeProcessor{failIDs: map[int64]error{1: errors.New("boom")}}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: proc, Sleep: noSleep}

	processed, err := runner.Run(context.Background())
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if processed != 1 {
		t.Errorf("processed = %d, want 1", processed)
	}
	wantCompletes := []completeCall{{sliceID: 1, status: "FAILED"}, {sliceID: 2, status: "DONE"}}
	if len(claimer.completes) != len(wantCompletes) {
		t.Fatalf("completes = %#v, want %#v", claimer.completes, wantCompletes)
	}
	for i, want := range wantCompletes {
		if claimer.completes[i] != want {
			t.Errorf("complete[%d] = %#v, want %#v", i, claimer.completes[i], want)
		}
	}
}

func TestRunnerRetriesTransientClaimError(t *testing.T) {
	s1 := Slice{ID: 1}
	claimer := &fakeClaimer{
		errs:   []error{errors.New("temporary")},
		slices: []*Slice{&s1},
	}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: &fakeProcessor{}, Sleep: noSleep}

	processed, err := runner.Run(context.Background())
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if processed != 1 {
		t.Errorf("processed = %d, want 1", processed)
	}
	if claimer.claimCalls != 3 {
		t.Errorf("claim calls = %d, want 3 (error, slice, empty)", claimer.claimCalls)
	}
}

func TestRunnerGivesUpAfterClaimRetryBudget(t *testing.T) {
	claimer := &fakeClaimer{alwaysErr: errors.New("api down")}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: &fakeProcessor{}, Sleep: noSleep}

	processed, err := runner.Run(context.Background())
	if err == nil {
		t.Fatal("Run = nil error, want error")
	}
	if processed != 0 {
		t.Errorf("processed = %d, want 0", processed)
	}
	if claimer.claimCalls != 5 {
		t.Errorf("claim calls = %d, want 5", claimer.claimCalls)
	}
}

func TestRunnerRespectsCancelledContext(t *testing.T) {
	claimer := &fakeClaimer{slices: []*Slice{{ID: 1}}}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: &fakeProcessor{}, Sleep: noSleep}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	processed, err := runner.Run(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run error = %v, want context.Canceled", err)
	}
	if processed != 0 {
		t.Errorf("processed = %d, want 0", processed)
	}
	if claimer.claimCalls != 0 {
		t.Errorf("claim calls = %d, want 0", claimer.claimCalls)
	}
}

func TestSimulatedProcessorCapsWorkAndHonoursContext(t *testing.T) {
	proc := &SimulatedProcessor{Password: "secret", MaxMessages: 3}
	if err := proc.Process(context.Background(), Slice{MessageCount: 100}); err != nil {
		t.Fatalf("Process error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := proc.Process(ctx, Slice{MessageCount: 100}); !errors.Is(err, context.Canceled) {
		t.Errorf("Process error = %v, want context.Canceled", err)
	}
}

func TestLiveProcessorNotConfigured(t *testing.T) {
	proc := &LiveProcessor{}
	err := proc.Process(context.Background(), Slice{ID: 1})
	if err == nil {
		t.Fatal("Process = nil error, want not-configured error")
	}
	if !strings.Contains(err.Error(), "live session client not configured") {
		t.Errorf("Process error = %q, want mention of live session client", err)
	}
}
