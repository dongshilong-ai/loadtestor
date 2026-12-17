package coordinator

import (
	"errors"
	"strconv"
	"strings"

	"example.com/loadtest/internal/model"
)

const (
	defaultNamespace  = "loadtest"
	defaultCaptureDir = "/captures"
	// workerSpecPlaceholder is the in-pod path a future ConfigMap builder will
	// mount the shards JSON at.
	workerSpecPlaceholder = "/config/shards.json"
	maxJobNameLength      = 63
)

// Options configures how worker Jobs are built. It is a plain value type so it
// can be embedded in the Coordinator and overridden per run.
type Options struct {
	Namespace    string // default "loadtest"
	WorkerImage  string // required for Start
	CaptureImage string // tcpdump sidecar image
	PVCName      string
	CaptureDir   string // default "/captures"
	BackoffLimit int32  // default 0
}

// WorkerJobSpec is the cluster-independent description of a worker Job. A
// client-go backed JobOrchestrator (deferred) translates it into a real
// batchv1.Job.
type WorkerJobSpec struct {
	Name         string
	Namespace    string
	Parallelism  int32
	Completions  int32
	WorkerImage  string
	CaptureImage string
	PVCName      string
	CaptureDir   string
	Shards       []model.Shard
	Endpoints    []string
	RunID        string
	Seed         int64
	BackoffLimit int32
	Env          map[string]string
}

// withDefaults fills in zero-value options with their defaults. BackoffLimit
// already defaults to 0 and needs no handling.
func (o Options) withDefaults() Options {
	if o.Namespace == "" {
		o.Namespace = defaultNamespace
	}
	if o.CaptureDir == "" {
		o.CaptureDir = defaultCaptureDir
	}
	return o
}

// BuildWorkerJobSpec validates inputs and produces a WorkerJobSpec. Shards and
// endpoints are copied so later mutation of the caller's slices does not leak
// into the spec.
func BuildWorkerJobSpec(run model.Run, shards []model.Shard, o Options) (WorkerJobSpec, error) {
	if len(shards) == 0 {
		return WorkerJobSpec{}, errors.New("worker job spec requires at least one shard")
	}
	if o.WorkerImage == "" {
		return WorkerJobSpec{}, errors.New("worker image is required")
	}
	if o.PVCName == "" {
		return WorkerJobSpec{}, errors.New("pvc name is required")
	}

	o = o.withDefaults()

	shardsCopy := append([]model.Shard(nil), shards...)
	endpointsCopy := append([]string(nil), run.Endpoints...)
	parallelism := int32(len(shards))

	spec := WorkerJobSpec{
		Name:         JobName(run.ID),
		Namespace:    o.Namespace,
		Parallelism:  parallelism,
		Completions:  parallelism,
		WorkerImage:  o.WorkerImage,
		CaptureImage: o.CaptureImage,
		PVCName:      o.PVCName,
		CaptureDir:   o.CaptureDir,
		Shards:       shardsCopy,
		Endpoints:    endpointsCopy,
		RunID:        run.ID,
		Seed:         run.Seed,
		BackoffLimit: o.BackoffLimit,
		Env: map[string]string{
			"RUN_ID":      run.ID,
			"SEED":        strconv.FormatInt(run.Seed, 10),
			"CAPTURE_DIR": o.CaptureDir,
			"ENDPOINTS":   strings.Join(endpointsCopy, ","),
			"WORKER_SPEC": workerSpecPlaceholder,
		},
	}
	return spec, nil
}

// JobName returns the Kubernetes Job name for a run. It is the single source
// of truth used by both BuildWorkerJobSpec and Coordinator.Stop.
func JobName(runID string) string {
	return sanitizeJobName("run-" + runID)
}

// sanitizeJobName returns a Kubernetes-safe Job name for a run identifier.
func sanitizeJobName(name string) string {
	return sanitizeLabelValue(name)
}

// sanitizeLabelValue lowercases value, collapses every run of non-alphanumeric
// characters into a single dash, trims leading/trailing dashes and truncates to
// the 63-character Kubernetes name/label-value limit.
func sanitizeLabelValue(value string) string {
	value = strings.ToLower(value)

	var b strings.Builder
	pendingDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
			continue
		}
		pendingDash = true
	}

	out := b.String()
	if len(out) > maxJobNameLength {
		out = out[:maxJobNameLength]
	}
	return strings.TrimRight(out, "-")
}
