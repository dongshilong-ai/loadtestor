package api

import (
	"context"

	"example.com/loadtest/internal/model"
)

// RunService starts and stops the worker workload backing a run. *coordinator.Coordinator
// satisfies this interface.
type RunService interface {
	Start(ctx context.Context, run model.Run) (string, error)
	Stop(ctx context.Context, run model.Run) error
}
