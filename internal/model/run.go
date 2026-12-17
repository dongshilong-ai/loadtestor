package model

type RunState string

const (
	StatePending    RunState = "PENDING"
	StateRunning    RunState = "RUNNING"
	StateParsing    RunState = "PARSING"
	StateFinalizing RunState = "FINALIZING"
	StateCompleted  RunState = "COMPLETED"
	StateFailed     RunState = "FAILED"
	StateStopped    RunState = "STOPPED"
)

type Run struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	MixID       string   `json:"mix_id"`
	TargetRate  float64  `json:"target_rate"`
	DurationSec int      `json:"duration_sec"`
	WorkerCount int      `json:"worker_count"`
	Endpoints   []string `json:"endpoints"`
	Seed        int64    `json:"seed"`
	State       RunState `json:"state"`
}
