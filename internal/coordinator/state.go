package coordinator

import (
	"fmt"

	"example.com/loadtest/internal/model"
)

// allowedTransitions enumerates the legal run state transitions. Terminal
// states (COMPLETED, FAILED, STOPPED) are intentionally absent: they have no
// outgoing transitions. Same-state transitions are never listed, so they are
// always rejected.
var allowedTransitions = map[model.RunState]map[model.RunState]bool{
	model.StatePending: {
		model.StateRunning: true,
		model.StateStopped: true,
		model.StateFailed:  true,
	},
	model.StateRunning: {
		model.StateParsing: true,
		model.StateStopped: true,
		model.StateFailed:  true,
	},
	model.StateParsing: {
		model.StateFinalizing: true,
		model.StateFailed:     true,
	},
	model.StateFinalizing: {
		model.StateCompleted: true,
		model.StateFailed:    true,
	},
}

// CanTransition reports whether a run may move directly from state from to
// state to. Same-state and out-of-terminal transitions return false.
func CanTransition(from, to model.RunState) bool {
	return allowedTransitions[from][to]
}

// Transition validates a state change, returning an error describing the
// rejected from -> to transition when it is not allowed.
func Transition(from, to model.RunState) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("invalid run state transition: %s -> %s", from, to)
	}
	return nil
}
