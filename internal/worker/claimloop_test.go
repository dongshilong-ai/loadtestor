package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type completeCall struct {
	sliceID int64
	status  string
}

type userReleaseCall struct {
	userID   string
	workerID string
}

type sliceReleaseCall struct {
	runID    string
	sliceID  int64
	workerID string
}

type fakeClaimer struct {
	slices     []*Slice
	index      int
	errs       []error
	alwaysErr  error
	claimCalls int
	workerIDs  []string
	completes  []completeCall

	users          []*WorkerCred
	userIndex      int
	claimUserErrs  []error
	userProtocols  []string
	userWorkerIDs  []string
	userReleases   []userReleaseCall
	sliceReleases  []sliceReleaseCall
	completeErrors []error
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
	if len(f.completeErrors) > 0 {
		err := f.completeErrors[0]
		f.completeErrors = f.completeErrors[1:]
		return err
	}
	return nil
}

func (f *fakeClaimer) ClaimUser(_ context.Context, protocol, workerID string) (*WorkerCred, error) {
	f.userProtocols = append(f.userProtocols, protocol)
	f.userWorkerIDs = append(f.userWorkerIDs, workerID)
	if len(f.claimUserErrs) > 0 {
		err := f.claimUserErrs[0]
		f.claimUserErrs = f.claimUserErrs[1:]
		return nil, err
	}
	if f.userIndex >= len(f.users) {
		return nil, nil
	}
	u := f.users[f.userIndex]
	f.userIndex++
	return u, nil
}

func (f *fakeClaimer) ReleaseUser(_ context.Context, userID, workerID string) error {
	f.userReleases = append(f.userReleases, userReleaseCall{userID: userID, workerID: workerID})
	return nil
}

func (f *fakeClaimer) ReleaseSlice(_ context.Context, runID string, sliceID int64, workerID string) error {
	f.sliceReleases = append(f.sliceReleases, sliceReleaseCall{runID: runID, sliceID: sliceID, workerID: workerID})
	return nil
}

type processCall struct {
	slice Slice
	user  WorkerCred
}

type fakeProcessor struct {
	processed []processCall
	failIDs   map[int64]error
}

func (f *fakeProcessor) Process(_ context.Context, s Slice, u WorkerCred) error {
	f.processed = append(f.processed, processCall{slice: s, user: u})
	if err, ok := f.failIDs[s.ID]; ok {
		return err
	}
	return nil
}

func noSleep(context.Context, time.Duration) error { return nil }

func TestRunnerLeasesUserProcessesAndReleases(t *testing.T) {
	s1 := Slice{ID: 1, RunID: "run-1", PlanID: "p1", Protocol: "fix", MessageStart: 0, MessageCount: 10}
	s2 := Slice{ID: 2, RunID: "run-1", PlanID: "p2", Protocol: "fix", MessageStart: 10, MessageCount: 5}
	u1 := &WorkerCred{ID: "user-1", Name: "alice", Endpoint: "fix:1", Protocol: "fix", Password: "pw1"}
	u2 := &WorkerCred{ID: "user-2", Name: "bob", Endpoint: "fix:2", Protocol: "fix", Password: "pw2"}
	claimer := &fakeClaimer{slices: []*Slice{&s1, &s2}, users: []*WorkerCred{u1, u2}}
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
	wantProtocols := []string{"fix", "fix"}
	if len(claimer.userProtocols) != len(wantProtocols) {
		t.Fatalf("ClaimUser protocols = %#v, want %#v", claimer.userProtocols, wantProtocols)
	}
	for i, want := range wantProtocols {
		if claimer.userProtocols[i] != want {
			t.Errorf("ClaimUser[%d] protocol = %q, want %q", i, claimer.userProtocols[i], want)
		}
		if claimer.userWorkerIDs[i] != "worker-1" {
			t.Errorf("ClaimUser[%d] worker_id = %q, want worker-1", i, claimer.userWorkerIDs[i])
		}
	}
	if len(proc.processed) != 2 {
		t.Fatalf("processed slices = %d, want 2", len(proc.processed))
	}
	if proc.processed[0].slice.ID != 1 || proc.processed[0].user.ID != "user-1" {
		t.Errorf("processed[0] = %#v, want slice 1 with user-1", proc.processed[0])
	}
	if proc.processed[1].slice.ID != 2 || proc.processed[1].user.ID != "user-2" {
		t.Errorf("processed[1] = %#v, want slice 2 with user-2", proc.processed[1])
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
	wantReleases := []userReleaseCall{
		{userID: "user-1", workerID: "worker-1"},
		{userID: "user-2", workerID: "worker-1"},
	}
	if len(claimer.userReleases) != len(wantReleases) {
		t.Fatalf("user releases = %#v, want %#v", claimer.userReleases, wantReleases)
	}
	for i, want := range wantReleases {
		if claimer.userReleases[i] != want {
			t.Errorf("release[%d] = %#v, want %#v", i, claimer.userReleases[i], want)
		}
	}
}

func TestRunnerPublishesCaptureEndpoint(t *testing.T) {
	dir := t.TempDir()
	endpointFile := filepath.Join(dir, "endpoint")
	readyFile := filepath.Join(dir, "capture-ready")
	t.Setenv("CAPTURE_ENDPOINT_FILE", endpointFile)
	t.Setenv("CAPTURE_READY_FILE", readyFile)

	s1 := Slice{ID: 1, RunID: "run-1", Protocol: "fix", Seed: 42}
	u1 := &WorkerCred{ID: "user-1", Name: "alice", Endpoint: "10.0.0.5:9000", Protocol: "fix", Password: "pw"}
	if err := os.WriteFile(readyFile, []byte("10.0.0.5:9000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	claimer := &fakeClaimer{slices: []*Slice{&s1}, users: []*WorkerCred{u1}}
	proc := &fakeProcessor{}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: proc, Sleep: noSleep}

	if _, err := runner.Run(context.Background()); err != nil {
		t.Fatalf("Run error: %v", err)
	}
	body, err := os.ReadFile(endpointFile)
	if err != nil {
		t.Fatalf("read endpoint file: %v", err)
	}
	if got := strings.TrimSpace(string(body)); got != "10.0.0.5:9000" {
		t.Fatalf("endpoint file = %q, want 10.0.0.5:9000", got)
	}
	if len(proc.processed) != 1 {
		t.Fatalf("processed = %d, want 1", len(proc.processed))
	}
	if proc.processed[0].slice.Seed != 42 {
		t.Errorf("slice seed = %d, want 42", proc.processed[0].slice.Seed)
	}
}

func TestWaitForCaptureReady(t *testing.T) {
	dir := t.TempDir()
	readyFile := filepath.Join(dir, "capture-ready")
	if err := os.WriteFile(readyFile, []byte("10.0.0.5:9000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := waitForCaptureReady(context.Background(), readyFile, "10.0.0.5:9000", time.Second); err != nil {
		t.Fatalf("wait ready: %v", err)
	}
	if err := waitForCaptureReady(context.Background(), readyFile, "10.0.0.6:9000", 50*time.Millisecond); err == nil {
		t.Fatal("expected timeout for a different endpoint")
	}
}

func TestRunnerReleasesSliceAndExitsWhenNoUserAvailable(t *testing.T) {
	s1 := Slice{ID: 9, RunID: "run-1", Protocol: "fix"}
	claimer := &fakeClaimer{slices: []*Slice{&s1}}
	proc := &fakeProcessor{}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: proc, Sleep: noSleep}

	processed, err := runner.Run(context.Background())
	if err != nil {
		t.Fatalf("Run error = %v, want nil", err)
	}
	if processed != 0 {
		t.Errorf("processed = %d, want 0", processed)
	}
	if len(proc.processed) != 0 {
		t.Errorf("processor calls = %d, want 0", len(proc.processed))
	}
	if len(claimer.completes) != 0 {
		t.Errorf("completes = %#v, want none", claimer.completes)
	}
	want := []sliceReleaseCall{{runID: "run-1", sliceID: 9, workerID: "worker-1"}}
	if len(claimer.sliceReleases) != len(want) {
		t.Fatalf("slice releases = %#v, want %#v", claimer.sliceReleases, want)
	}
	for i := range want {
		if claimer.sliceReleases[i] != want[i] {
			t.Errorf("slice release[%d] = %#v, want %#v", i, claimer.sliceReleases[i], want[i])
		}
	}
	if claimer.claimCalls != 1 {
		t.Errorf("claim calls = %d, want 1", claimer.claimCalls)
	}
}

func TestRunnerReleasesUserAndContinuesOnProcessorError(t *testing.T) {
	s1 := Slice{ID: 1, RunID: "run-1", Protocol: "fix"}
	s2 := Slice{ID: 2, RunID: "run-1", Protocol: "fix"}
	u1 := &WorkerCred{ID: "user-1"}
	u2 := &WorkerCred{ID: "user-2"}
	claimer := &fakeClaimer{slices: []*Slice{&s1, &s2}, users: []*WorkerCred{u1, u2}}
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
	wantReleases := []string{"user-1", "user-2"}
	if len(claimer.userReleases) != len(wantReleases) {
		t.Fatalf("user releases = %#v, want %#v", claimer.userReleases, wantReleases)
	}
	for i, want := range wantReleases {
		if claimer.userReleases[i].userID != want {
			t.Errorf("release[%d] user = %q, want %q", i, claimer.userReleases[i].userID, want)
		}
	}
}

func TestRunnerRoutesSliceProtocolToUserClaim(t *testing.T) {
	s1 := Slice{ID: 1, RunID: "run-1", Protocol: "bin"}
	u1 := &WorkerCred{ID: "user-1", Protocol: "bin"}
	claimer := &fakeClaimer{slices: []*Slice{&s1}, users: []*WorkerCred{u1}}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: &fakeProcessor{}, Sleep: noSleep}

	if _, err := runner.Run(context.Background()); err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(claimer.userProtocols) != 1 || claimer.userProtocols[0] != "bin" {
		t.Fatalf("ClaimUser protocols = %#v, want [bin]", claimer.userProtocols)
	}
}

func TestRunnerDefaultsEmptyProtocolToFix(t *testing.T) {
	s1 := Slice{ID: 1, RunID: "run-1"}
	u1 := &WorkerCred{ID: "user-1"}
	claimer := &fakeClaimer{slices: []*Slice{&s1}, users: []*WorkerCred{u1}}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: &fakeProcessor{}, Sleep: noSleep}

	if _, err := runner.Run(context.Background()); err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(claimer.userProtocols) != 1 || claimer.userProtocols[0] != "fix" {
		t.Fatalf("ClaimUser protocols = %#v, want [fix]", claimer.userProtocols)
	}
}

func TestRunnerReleasesUserWhenCompleteFails(t *testing.T) {
	s1 := Slice{ID: 1, RunID: "run-1", Protocol: "fix"}
	u1 := &WorkerCred{ID: "user-1"}
	claimer := &fakeClaimer{
		slices:         []*Slice{&s1},
		users:          []*WorkerCred{u1},
		completeErrors: []error{errors.New("api down")},
	}
	runner := &Runner{Client: claimer, WorkerID: "worker-1", Processor: &fakeProcessor{}, Sleep: noSleep}

	processed, err := runner.Run(context.Background())
	if err == nil {
		t.Fatal("Run = nil error, want error")
	}
	if processed != 0 {
		t.Errorf("processed = %d, want 0", processed)
	}
	if len(claimer.userReleases) != 1 || claimer.userReleases[0].userID != "user-1" {
		t.Errorf("user releases = %#v, want one release for user-1", claimer.userReleases)
	}
}

func TestRunnerRetriesTransientClaimError(t *testing.T) {
	s1 := Slice{ID: 1, RunID: "run-1", Protocol: "fix"}
	u1 := &WorkerCred{ID: "user-1"}
	claimer := &fakeClaimer{
		errs:   []error{errors.New("temporary")},
		slices: []*Slice{&s1},
		users:  []*WorkerCred{u1},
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
	proc := &SimulatedProcessor{MaxMessages: 3}
	cred := WorkerCred{ID: "user-1", Name: "alice", Endpoint: "fix:1", Protocol: "fix", Password: "secret"}
	if err := proc.Process(context.Background(), Slice{MessageCount: 100}, cred); err != nil {
		t.Fatalf("Process error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := proc.Process(ctx, Slice{MessageCount: 100}, cred); !errors.Is(err, context.Canceled) {
		t.Errorf("Process error = %v, want context.Canceled", err)
	}
}

func TestLiveProcessorNotConfigured(t *testing.T) {
	proc := &LiveProcessor{}
	err := proc.Process(context.Background(), Slice{ID: 1}, WorkerCred{ID: "user-1"})
	if err == nil {
		t.Fatal("Process = nil error, want not-configured error")
	}
	if !strings.Contains(err.Error(), "live session client not configured") {
		t.Errorf("Process error = %q, want mention of live session client", err)
	}
}
