package worker

import (
	"context"
	"time"
)

type Clock interface {
	Now() time.Time
	Sleep(time.Duration)
}

type RealClock struct{}

func (RealClock) Now() time.Time        { return time.Now() }
func (RealClock) Sleep(d time.Duration) { time.Sleep(d) }

type Profile struct {
	Base       float64
	RampPerSec float64
	Max        float64
}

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
			s.clock.Sleep(time.Millisecond)
			continue
		}

		deficit := 1 - s.tokens
		wait := time.Duration(deficit / rate * float64(time.Second))
		if wait <= 0 {
			wait = time.Nanosecond
		}
		s.clock.Sleep(wait)

		if err := ctx.Err(); err != nil {
			return err
		}
	}
}
