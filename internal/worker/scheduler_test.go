package worker

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.now = c.now.Add(d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}

type blockingClock struct {
	now         time.Time
	afterCalled chan struct{}
}

func (c *blockingClock) Now() time.Time { return c.now }

func (c *blockingClock) After(time.Duration) <-chan time.Time {
	if c.afterCalled != nil {
		select {
		case c.afterCalled <- struct{}{}:
		default:
		}
	}
	return make(chan time.Time)
}

func TestConstantRateCount(t *testing.T) {
	clk := &fakeClock{now: time.Unix(0, 0)}
	start := clk.now
	s := NewScheduler(ConstantProfile(100), clk)

	count := 0
	for clk.now.Sub(start) < time.Second {
		if err := s.Wait(context.Background()); err != nil {
			t.Fatalf("Wait: %v", err)
		}
		count++
	}

	if count < 95 || count > 105 {
		t.Fatalf("count=%d, want 95..105", count)
	}
}

func TestCanceledContext(t *testing.T) {
	clk := &fakeClock{now: time.Unix(0, 0)}
	s := NewScheduler(ConstantProfile(100), clk)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := s.Wait(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v, want context.Canceled", err)
	}
}

func TestWaitCancelsDuringBlockedWait(t *testing.T) {
	clk := &blockingClock{
		now:         time.Unix(0, 0),
		afterCalled: make(chan struct{}, 1),
	}
	s := NewScheduler(ConstantProfile(1), clk)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- s.Wait(ctx) }()

	select {
	case <-clk.afterCalled:
	case <-time.After(time.Second):
		t.Fatal("Wait never called Clock.After")
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v, want context.Canceled", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Wait did not return promptly after cancel")
	}
}

func TestProfileAt(t *testing.T) {
	if got := ConstantProfile(100).At(time.Second); got != 100 {
		t.Fatalf("ConstantProfile.At(1s)=%v, want 100", got)
	}
	if got := (Profile{Base: 100, RampPerSec: 100}).At(time.Second); got != 200 {
		t.Fatalf("ramp At(1s)=%v, want 200", got)
	}
	if got := (Profile{Base: 100, RampPerSec: 100, Max: 150}).At(time.Second); got != 150 {
		t.Fatalf("capped At(1s)=%v, want 150", got)
	}
	if got := (Profile{Base: 42, RampPerSec: 100}).At(0); got != 42 {
		t.Fatalf("At(0)=%v, want 42", got)
	}
	if got := (Profile{Base: -10, RampPerSec: 0}).At(time.Second); got < 0 {
		t.Fatalf("At(1s)=%v, want non-negative", got)
	}
	if got := (Profile{Base: 100, RampPerSec: 100, Max: 0}).At(10 * time.Second); got != 1100 {
		t.Fatalf("unlimited Max At(10s)=%v, want 1100", got)
	}
}

func TestRampIncreasesThroughput(t *testing.T) {
	const window = time.Second
	const base = 100.0

	run := func(p Profile) int {
		clk := &fakeClock{now: time.Unix(0, 0)}
		start := clk.now
		s := NewScheduler(p, clk)
		count := 0
		for clk.now.Sub(start) < window {
			if err := s.Wait(context.Background()); err != nil {
				t.Fatalf("Wait: %v", err)
			}
			count++
		}
		return count
	}

	flat := run(ConstantProfile(base))
	ramp := run(Profile{Base: base, RampPerSec: base})

	if ramp <= flat {
		t.Fatalf("ramp=%d, want strictly greater than flat=%d", ramp, flat)
	}
	if ramp < flat+10 {
		t.Fatalf("ramp=%d, want clear margin over flat=%d", ramp, flat)
	}
}

func TestRealClockSmoke(t *testing.T) {
	s := NewScheduler(ConstantProfile(1000), RealClock{})
	for i := 0; i < 3; i++ {
		if err := s.Wait(context.Background()); err != nil {
			t.Fatalf("Wait: %v", err)
		}
	}
}
