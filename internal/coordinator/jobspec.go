package coordinator

import (
	"errors"
	"strings"

	"example.com/loadtest/internal/model"
)

const (
	defaultNamespace  = "loadtest"
	defaultCaptureDir = "/captures"
	maxJobNameLength  = 63
)

// Options configures how worker Jobs are built. It is a plain value type so it
// can be embedded in the Coordinator and overridden per run.
type Options struct {
	Namespace              string // default "loadtest"
	WorkerImage            string // required for Start
	CaptureImage           string // tcpdump sidecar image
	PVCName                string
	CaptureDir             string // default "/captures"
	APIBaseURL             string // required: worker claim API base URL
	CaptureScriptConfigMap string // optional: ConfigMap with capture.sh
	BackoffLimit           int32  // default 0
	WorkerMode             string // "simulate" or "live"; empty leaves the worker default
	LMEKeySecret           string // optional: Secret containing the LME RSA public key
	LMEKeySecretKey        string // key within LMEKeySecret, default "public.pem"
}

// WorkerJobSpec is the cluster-independent description of a worker Job. A
// client-go backed JobOrchestrator translates it into a real batchv1.Job.
// Traffic settings (endpoints, seed, plan) are NOT part of the Job: the worker
// claims a work slice (which carries them) and leases a user for its endpoint.
type WorkerJobSpec struct {
	Name                   string
	Namespace              string
	Parallelism            int32
	Completions            int32
	WorkerImage            string
	CaptureImage           string
	PVCName                string
	CaptureDir             string
	Shards                 []model.Shard
	RunID                  string
	APIBaseURL             string
	CaptureScriptConfigMap string
	BackoffLimit           int32
	WorkerMode             string
	LMEKeySecret           string
	LMEKeySecretKey        string
	Env                    map[string]string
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
	if o.APIBaseURL == "" {
		return WorkerJobSpec{}, errors.New("api base url is required")
	}

	o = o.withDefaults()
	if o.LMEKeySecret != "" && o.LMEKeySecretKey == "" {
		o.LMEKeySecretKey = "public.pem"
	}

	env := map[string]string{
		"RUN_ID":                run.ID,
		"API_BASE_URL":          o.APIBaseURL,
		"CAPTURE_DIR":           o.CaptureDir,
		"CAPTURE_ENDPOINT_FILE": "/run/loadtest/endpoint",
		"CAPTURE_READY_FILE":    "/run/loadtest/capture-ready",
	}
	if o.WorkerMode != "" {
		env["WORKER_MODE"] = o.WorkerMode
	}
	if o.LMEKeySecret != "" {
		env["LME_PUBLIC_KEY_FILE"] = "/etc/lme/" + o.LMEKeySecretKey
	}

	shardsCopy := append([]model.Shard(nil), shards...)
	parallelism := int32(len(shards))

	spec := WorkerJobSpec{
		Name:                   JobName(run.ID),
		Namespace:              o.Namespace,
		Parallelism:            parallelism,
		Completions:            parallelism,
		WorkerImage:            o.WorkerImage,
		CaptureImage:           o.CaptureImage,
		PVCName:                o.PVCName,
		CaptureDir:             o.CaptureDir,
		Shards:                 shardsCopy,
		RunID:                  run.ID,
		APIBaseURL:             o.APIBaseURL,
		CaptureScriptConfigMap: o.CaptureScriptConfigMap,
		BackoffLimit:           o.BackoffLimit,
		WorkerMode:             o.WorkerMode,
		LMEKeySecret:           o.LMEKeySecret,
		LMEKeySecretKey:        o.LMEKeySecretKey,
		Env:                    env,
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
