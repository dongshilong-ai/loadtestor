package worker

import (
	"context"
	"time"
)

// Clock abstracts time so the scheduler can be driven by a virtual clock in
// tests. After mirrors time.After and must return a channel that becomes ready
// once d has elapsed.
type Clock interface {
	Now() time.Time
	After(time.Duration) <-chan time.Time
}

// RealClock is the production Clock backed by the time package.
type RealClock struct{}

func (RealClock) Now() time.Time                         { return time.Now() }
func (RealClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

type Profile struct {
	Base       float64
	RampPerSec float64
	// Max caps the rate returned by At. Max <= 0 means unlimited.
	Max float64
}

// At returns the rate at the given elapsed time since the scheduler started:
// Base + RampPerSec*elapsed, capped at Max when Max > 0 and never negative.
func (p Profile) At(elapsed time.Duration) float64 {
	rate := p.Base + p.RampPerSec*elapsed.Seconds()
	if p.Max > 0 && rate > p.Max {
		rate = p.Max
	}
	if rate < 0 {
		rate = 0
	}
	return rate
}

func ConstantProfile(rate float64) Profile {
	return Profile{Base: rate}
}

// Scheduler is a token-bucket rate limiter driven by an injected Clock.
//
// A Scheduler is NOT goroutine-safe: start, last and tokens are mutable and
// unsynchronized. It must be owned and driven by a single goroutine.
type Scheduler struct {
	profile Profile
	clock   Clock
	start   time.Time
	last    time.Time
	tokens  float64
}

func NewScheduler(p Profile, clock Clock) *Scheduler {
	now := clock.Now()
	return &Scheduler{
		profile: p,
		clock:   clock,
		start:   now,
		last:    now,
	}
}

// Wait blocks until one token is available or ctx is cancelled, in which case
// it returns ctx.Err(). Tokens accrue at Profile.At's current rate; accrual is
// capped at one token so idle gaps do not produce bursts. Wait is not
// goroutine-safe; callers must serialize use of a single Scheduler.
func (s *Scheduler) Wait(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		now := s.clock.Now()
		rate := s.profile.At(now.Sub(s.start))
		if rate > 0 {
			s.tokens += now.Sub(s.last).Seconds() * rate
		}
		s.last = now
		if s.tokens > 1 {
			s.tokens = 1
		}
		if s.tokens >= 1 {
			s.tokens--
			return nil
		}

		if rate <= 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-s.clock.After(time.Millisecond):
			}
			continue
		}

		deficit := 1 - s.tokens
		wait := time.Duration(deficit / rate * float64(time.Second))
		if wait <= 0 {
			wait = time.Nanosecond
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.clock.After(wait):
		}
	}
}
