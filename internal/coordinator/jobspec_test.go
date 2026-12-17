package coordinator

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"example.com/loadtest/internal/model"
)

func sampleRun() model.Run {
	return model.Run{
		ID:          "Run-ABC_123",
		Name:        "smoke",
		TargetRate:  10,
		DurationSec: 10,
		WorkerCount: 2,
		Endpoints:   []string{"10.0.0.1:9000", "10.0.0.2:9000"},
		Seed:        42,
	}
}

func sampleOptions() Options {
	return Options{
		Namespace:    "loadtest",
		WorkerImage:  "registry/worker:latest",
		CaptureImage: "registry/capture:latest",
		PVCName:      "capture-pvc",
		CaptureDir:   "/captures",
	}
}

func sampleShards() []model.Shard {
	return []model.Shard{
		{ID: 0, StartIndex: 0, Count: 4, Rate: 4, Seed: 42},
		{ID: 1, StartIndex: 4, Count: 3, Rate: 3, Seed: 43},
		{ID: 2, StartIndex: 7, Count: 3, Rate: 3, Seed: 44},
	}
}

func TestBuildWorkerJobSpec(t *testing.T) {
	run := sampleRun()
	shards := sampleShards()

	spec, err := BuildWorkerJobSpec(run, shards, sampleOptions())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if spec.Parallelism != 3 || spec.Completions != 3 {
		t.Errorf("parallelism/completions = %d/%d, want 3/3", spec.Parallelism, spec.Completions)
	}
	if !strings.HasPrefix(spec.Name, "run-") {
		t.Errorf("name %q missing run- prefix", spec.Name)
	}
	if spec.Namespace != "loadtest" {
		t.Errorf("namespace = %q", spec.Namespace)
	}
	if spec.WorkerImage != "registry/worker:latest" {
		t.Errorf("worker image = %q", spec.WorkerImage)
	}
	if spec.CaptureImage != "registry/capture:latest" {
		t.Errorf("capture image = %q", spec.CaptureImage)
	}
	if spec.PVCName != "capture-pvc" {
		t.Errorf("pvc = %q", spec.PVCName)
	}
	if spec.CaptureDir != "/captures" {
		t.Errorf("capture dir = %q", spec.CaptureDir)
	}
	if spec.RunID != run.ID {
		t.Errorf("run id = %q, want %q", spec.RunID, run.ID)
	}
	if spec.Seed != run.Seed {
		t.Errorf("seed = %d, want %d", spec.Seed, run.Seed)
	}
	if spec.BackoffLimit != 0 {
		t.Errorf("backoff limit = %d, want 0", spec.BackoffLimit)
	}

	if !reflect.DeepEqual(spec.Shards, shards) {
		t.Errorf("shards not copied: %+v", spec.Shards)
	}
	if !reflect.DeepEqual(spec.Endpoints, run.Endpoints) {
		t.Errorf("endpoints = %+v, want %+v", spec.Endpoints, run.Endpoints)
	}

	if spec.Env["RUN_ID"] != run.ID {
		t.Errorf("RUN_ID = %q", spec.Env["RUN_ID"])
	}
	if spec.Env["SEED"] != "42" {
		t.Errorf("SEED = %q", spec.Env["SEED"])
	}
	if spec.Env["CAPTURE_DIR"] != "/captures" {
		t.Errorf("CAPTURE_DIR = %q", spec.Env["CAPTURE_DIR"])
	}
	if spec.Env["ENDPOINTS"] != "10.0.0.1:9000,10.0.0.2:9000" {
		t.Errorf("ENDPOINTS = %q", spec.Env["ENDPOINTS"])
	}
	if spec.Env["WORKER_SPEC"] != "/config/shards.json" {
		t.Errorf("WORKER_SPEC = %q", spec.Env["WORKER_SPEC"])
	}
}

func TestBuildWorkerJobSpecCopiesSlices(t *testing.T) {
	run := sampleRun()
	shards := sampleShards()

	spec, err := BuildWorkerJobSpec(run, shards, sampleOptions())
	if err != nil {
		t.Fatal(err)
	}

	shards[0].Count = 999
	run.Endpoints[0] = "mutated"
	if spec.Shards[0].Count == 999 {
		t.Error("shards slice aliased input")
	}
	if spec.Endpoints[0] == "mutated" {
		t.Error("endpoints slice aliased input")
	}
}

func TestBuildWorkerJobSpecDefaults(t *testing.T) {
	o := Options{
		WorkerImage: "registry/worker:latest",
		PVCName:     "capture-pvc",
	}
	spec, err := BuildWorkerJobSpec(sampleRun(), sampleShards(), o)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Namespace != "loadtest" {
		t.Errorf("default namespace = %q, want loadtest", spec.Namespace)
	}
	if spec.CaptureDir != "/captures" {
		t.Errorf("default capture dir = %q, want /captures", spec.CaptureDir)
	}
	if spec.BackoffLimit != 0 {
		t.Errorf("default backoff limit = %d, want 0", spec.BackoffLimit)
	}
	if spec.Env["CAPTURE_DIR"] != "/captures" {
		t.Errorf("env CAPTURE_DIR = %q", spec.Env["CAPTURE_DIR"])
	}
}

func TestBuildWorkerJobSpecBackoffLimitOverride(t *testing.T) {
	o := sampleOptions()
	o.BackoffLimit = 5
	spec, err := BuildWorkerJobSpec(sampleRun(), sampleShards(), o)
	if err != nil {
		t.Fatal(err)
	}
	if spec.BackoffLimit != 5 {
		t.Errorf("backoff limit = %d, want 5", spec.BackoffLimit)
	}
}

func TestBuildWorkerJobSpecErrors(t *testing.T) {
	if _, err := BuildWorkerJobSpec(sampleRun(), nil, sampleOptions()); err == nil {
		t.Error("expected error for empty shards")
	}

	o := sampleOptions()
	o.WorkerImage = ""
	if _, err := BuildWorkerJobSpec(sampleRun(), sampleShards(), o); err == nil {
		t.Error("expected error for empty worker image")
	}

	o = sampleOptions()
	o.PVCName = ""
	if _, err := BuildWorkerJobSpec(sampleRun(), sampleShards(), o); err == nil {
		t.Error("expected error for empty pvc")
	}
}

func TestBuildWorkerJobSpecNameSanitized(t *testing.T) {
	run := sampleRun()
	run.ID = "Run_With Spaces/And.UPPER-and-a-very-long-identifier-that-exceeds-the-sixty-three-char-limit"
	spec, err := BuildWorkerJobSpec(run, sampleShards(), sampleOptions())
	if err != nil {
		t.Fatal(err)
	}

	if len(spec.Name) > 63 {
		t.Errorf("name length = %d, want <=63: %q", len(spec.Name), spec.Name)
	}
	valid := regexp.MustCompile(`^[a-z0-9-]+$`)
	if !valid.MatchString(spec.Name) {
		t.Errorf("name %q contains invalid characters", spec.Name)
	}
	if !strings.HasPrefix(spec.Name, "run-") {
		t.Errorf("name %q missing run- prefix", spec.Name)
	}
	if strings.HasSuffix(spec.Name, "-") {
		t.Errorf("name %q ends with dash", spec.Name)
	}
}

func TestJobNameIsSingleSourceForSpec(t *testing.T) {
	run := sampleRun()
	spec, err := BuildWorkerJobSpec(run, sampleShards(), sampleOptions())
	if err != nil {
		t.Fatal(err)
	}
	if spec.Name != JobName(run.ID) {
		t.Errorf("spec name = %q, JobName = %q", spec.Name, JobName(run.ID))
	}
}

func TestJobNameSanitizes(t *testing.T) {
	got := JobName("Run_With Spaces/And.UPPER-and-a-very-long-identifier-that-exceeds-the-sixty-three-char-limit")
	if !strings.HasPrefix(got, "run-") {
		t.Errorf("JobName %q missing run- prefix", got)
	}
	if len(got) > 63 {
		t.Errorf("JobName length = %d, want <=63", len(got))
	}
	valid := regexp.MustCompile(`^[a-z0-9-]+$`)
	if !valid.MatchString(got) {
		t.Errorf("JobName %q contains invalid characters", got)
	}
}
