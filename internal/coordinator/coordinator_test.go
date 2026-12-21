package coordinator

import (
	"context"
	"errors"
	"testing"

	"example.com/loadtest/internal/model"
)

type createCall struct {
	spec WorkerJobSpec
}

type mockOrchestrator struct {
	created   []createCall
	name      string
	err       error
	deleted   []string
	deleteErr error
}

func (m *mockOrchestrator) Create(_ context.Context, spec WorkerJobSpec) (string, error) {
	m.created = append(m.created, createCall{spec: spec})
	if m.err != nil {
		return "", m.err
	}
	if m.name != "" {
		return m.name, nil
	}
	return spec.Name, nil
}

func (m *mockOrchestrator) Delete(_ context.Context, namespace, name string) error {
	m.deleted = append(m.deleted, namespace+"/"+name)
	return m.deleteErr
}

func baseRun() model.Run {
	return model.Run{
		ID:          "run1",
		Name:        "smoke",
		TargetRate:  10,
		DurationSec: 10,
		WorkerCount: 2,
		Endpoints:   []string{"10.0.0.1:9000"},
		Seed:        7,
		State:       model.StatePending,
	}
}

func validOptions() Options {
	return Options{
		Namespace:    "loadtest",
		WorkerImage:  "registry/worker:latest",
		CaptureImage: "registry/capture:latest",
		PVCName:      "capture-pvc",
		APIBaseURL:   "http://loadtest-api:8080",
	}
}

func TestStartPlansShardsAndCreatesJob(t *testing.T) {
	dir := "testjob"
	mock := &mockOrchestrator{name: dir}
	c := &Coordinator{Ork: mock, Options: validOptions()}

	name, err := c.Start(context.Background(), baseRun())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != dir {
		t.Errorf("name = %q, want %q", name, dir)
	}
	if len(mock.created) != 1 {
		t.Fatalf("Create called %d times, want 1", len(mock.created))
	}
	spec := mock.created[0].spec
	if spec.Parallelism != 2 || spec.Completions != 2 {
		t.Errorf("parallelism/completions = %d/%d, want 2/2", spec.Parallelism, spec.Completions)
	}
	if len(spec.Shards) != 2 {
		t.Errorf("shards = %d, want 2", len(spec.Shards))
	}
	if spec.RunID != "run1" {
		t.Errorf("run id = %q", spec.RunID)
	}
}

func TestStartZeroTotal(t *testing.T) {
	mock := &mockOrchestrator{}
	c := &Coordinator{Ork: mock, Options: validOptions()}

	run := baseRun()
	run.TargetRate = 0
	if _, err := c.Start(context.Background(), run); err == nil {
		t.Error("expected error for zero total")
	}
	if len(mock.created) != 0 {
		t.Error("Create should not be called for zero total")
	}
}

func TestStartPropagatesOrchestratorError(t *testing.T) {
	sentinel := errors.New("create boom")
	mock := &mockOrchestrator{err: sentinel}
	c := &Coordinator{Ork: mock, Options: validOptions()}

	_, err := c.Start(context.Background(), baseRun())
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want %v", err, sentinel)
	}
}

func TestStartPropagatesOptions(t *testing.T) {
	mock := &mockOrchestrator{}
	opts := Options{
		Namespace:    "custom-ns",
		WorkerImage:  "img/worker:v2",
		CaptureImage: "img/capture:v2",
		PVCName:      "custom-pvc",
		CaptureDir:   "/data",
		APIBaseURL:   "http://api.custom:8080",
		BackoffLimit: 3,
	}
	c := &Coordinator{Ork: mock, Options: opts}

	if _, err := c.Start(context.Background(), baseRun()); err != nil {
		t.Fatal(err)
	}
	if len(mock.created) != 1 {
		t.Fatalf("Create called %d times", len(mock.created))
	}
	spec := mock.created[0].spec
	if spec.Namespace != opts.Namespace {
		t.Errorf("namespace = %q", spec.Namespace)
	}
	if spec.WorkerImage != opts.WorkerImage {
		t.Errorf("worker image = %q", spec.WorkerImage)
	}
	if spec.CaptureImage != opts.CaptureImage {
		t.Errorf("capture image = %q", spec.CaptureImage)
	}
	if spec.PVCName != opts.PVCName {
		t.Errorf("pvc = %q", spec.PVCName)
	}
	if spec.CaptureDir != opts.CaptureDir {
		t.Errorf("capture dir = %q", spec.CaptureDir)
	}
	if spec.BackoffLimit != opts.BackoffLimit {
		t.Errorf("backoff limit = %d", spec.BackoffLimit)
	}
}

func TestStartRequiresOrchestrator(t *testing.T) {
	c := &Coordinator{Options: validOptions()}
	if _, err := c.Start(context.Background(), baseRun()); err == nil {
		t.Error("expected error when orchestrator is nil")
	}
}

func TestStartRequiresWorkerImage(t *testing.T) {
	mock := &mockOrchestrator{}
	o := validOptions()
	o.WorkerImage = ""
	c := &Coordinator{Ork: mock, Options: o}
	if _, err := c.Start(context.Background(), baseRun()); err == nil {
		t.Error("expected error when worker image missing")
	}
	if len(mock.created) != 0 {
		t.Error("Create should not be called when options invalid")
	}
}

func TestStopDeletesSanitizedJobName(t *testing.T) {
	mock := &mockOrchestrator{}
	c := &Coordinator{Ork: mock, Options: validOptions()}

	run := baseRun()
	run.ID = "Run_ABC/123"
	if err := c.Stop(context.Background(), run); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.deleted) != 1 {
		t.Fatalf("Delete called %d times, want 1", len(mock.deleted))
	}
	if want := "loadtest/" + JobName(run.ID); mock.deleted[0] != want {
		t.Errorf("deleted = %q, want %q", mock.deleted[0], want)
	}
}

func TestStopUsesDefaultNamespace(t *testing.T) {
	mock := &mockOrchestrator{}
	c := &Coordinator{Ork: mock}
	if err := c.Stop(context.Background(), baseRun()); err != nil {
		t.Fatal(err)
	}
	if want := "loadtest/" + JobName("run1"); len(mock.deleted) != 1 || mock.deleted[0] != want {
		t.Fatalf("deleted = %v, want [%s]", mock.deleted, want)
	}
}

func TestStopWithoutOrchestrator(t *testing.T) {
	c := &Coordinator{Options: validOptions()}
	if err := c.Stop(context.Background(), baseRun()); err != nil {
		t.Fatalf("Stop without orchestrator = %v, want nil", err)
	}
}

func TestStopPropagatesError(t *testing.T) {
	sentinel := errors.New("delete boom")
	mock := &mockOrchestrator{deleteErr: sentinel}
	c := &Coordinator{Ork: mock, Options: validOptions()}
	if err := c.Stop(context.Background(), baseRun()); !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want %v", err, sentinel)
	}
}

func TestNoopOrchestrator(t *testing.T) {
	var o NoopOrchestrator
	name, err := o.Create(context.Background(), WorkerJobSpec{Name: "run-abc"})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if name != "simulated-run-abc" {
		t.Errorf("name = %q, want simulated-run-abc", name)
	}
	if err := o.Delete(context.Background(), "loadtest", "run-abc"); err != nil {
		t.Errorf("Delete error: %v", err)
	}
}
