package coordinator

import (
	"context"
	"errors"

	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/worker"
)

// JobOrchestrator abstracts the cluster operations needed to run a load test.
//
// TODO: implement a real client-go backed JobOrchestrator against batchv1
// Jobs. That is intentionally deferred so this package stays cluster-free and
// fully testable.
type JobOrchestrator interface {
	Create(ctx context.Context, spec WorkerJobSpec) (jobName string, err error)
	Delete(ctx context.Context, namespace, name string) error
}

// Coordinator turns a run into a worker Job via its JobOrchestrator.
type Coordinator struct {
	Ork     JobOrchestrator
	Options Options
}

// Start plans the run's shards, builds the worker job spec and creates the job
// through the orchestrator, returning the created job name.
func (c *Coordinator) Start(ctx context.Context, run model.Run) (string, error) {
	if c.Ork == nil {
		return "", errors.New("coordinator has no orchestrator")
	}

	total := int64(run.TargetRate * float64(run.DurationSec))
	if total <= 0 {
		return "", errors.New("run has zero total messages")
	}

	shards := worker.PlanShards(total, run.WorkerCount, run.TargetRate, run.Seed)
	spec, err := BuildWorkerJobSpec(run, shards, c.Options)
	if err != nil {
		return "", err
	}
	return c.Ork.Create(ctx, spec)
}

// Stop deletes the worker Job for run. A Coordinator without an orchestrator
// is a no-op, matching its local/demo mode.
func (c *Coordinator) Stop(ctx context.Context, run model.Run) error {
	if c.Ork == nil {
		return nil
	}
	return c.Ork.Delete(ctx, c.Options.withDefaults().Namespace, JobName(run.ID))
}

// NoopOrchestrator is a local/demo JobOrchestrator that simulates cluster
// operations without creating anything. Real client-go support is deferred.
type NoopOrchestrator struct{}

func (NoopOrchestrator) Create(_ context.Context, spec WorkerJobSpec) (string, error) {
	return "simulated-" + spec.Name, nil
}

func (NoopOrchestrator) Delete(context.Context, string, string) error { return nil }
