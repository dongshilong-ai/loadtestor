package coordinator

import (
	"testing"

	"example.com/loadtest/internal/model"
)

var allStates = []model.RunState{
	model.StatePending,
	model.StateRunning,
	model.StateParsing,
	model.StateFinalizing,
	model.StateCompleted,
	model.StateFailed,
	model.StateStopped,
}

func expectedTransitions() map[model.RunState][]model.RunState {
	return map[model.RunState][]model.RunState{
		model.StatePending:    {model.StateRunning, model.StateStopped, model.StateFailed},
		model.StateRunning:    {model.StateParsing, model.StateStopped, model.StateFailed},
		model.StateParsing:    {model.StateFinalizing, model.StateFailed},
		model.StateFinalizing: {model.StateCompleted, model.StateFailed},
		model.StateCompleted:  {},
		model.StateFailed:     {},
		model.StateStopped:    {},
	}
}

func isAllowed(from, to model.RunState) bool {
	for _, a := range expectedTransitions()[from] {
		if a == to {
			return true
		}
	}
	return false
}

func TestCanTransitionAllPairs(t *testing.T) {
	for _, from := range allStates {
		for _, to := range allStates {
			want := isAllowed(from, to)
			if got := CanTransition(from, to); got != want {
				t.Errorf("CanTransition(%s, %s)=%v, want %v", from, to, got, want)
			}
		}
	}
}

func TestTransitionAllowed(t *testing.T) {
	for _, from := range allStates {
		for _, to := range allStates {
			if !isAllowed(from, to) {
				continue
			}
			if err := Transition(from, to); err != nil {
				t.Errorf("Transition(%s, %s) unexpected error: %v", from, to, err)
			}
		}
	}
}

func TestTransitionDisallowed(t *testing.T) {
	for _, from := range allStates {
		for _, to := range allStates {
			if isAllowed(from, to) {
				continue
			}
			if err := Transition(from, to); err == nil {
				t.Errorf("Transition(%s, %s) expected error, got nil", from, to)
			}
		}
	}
}

func TestTransitionTerminalRejectsAll(t *testing.T) {
	terminal := []model.RunState{model.StateCompleted, model.StateFailed, model.StateStopped}
	for _, from := range terminal {
		for _, to := range allStates {
			if CanTransition(from, to) {
				t.Errorf("terminal %s should not transition to %s", from, to)
			}
			if err := Transition(from, to); err == nil {
				t.Errorf("Transition(%s, %s) expected error from terminal state", from, to)
			}
		}
	}
}

func TestTransitionSameStateRejected(t *testing.T) {
	for _, s := range allStates {
		if CanTransition(s, s) {
			t.Errorf("same-state transition %s -> %s should be disallowed", s, s)
		}
		if err := Transition(s, s); err == nil {
			t.Errorf("Transition(%s, %s) expected error for same state", s, s)
		}
	}
}
