package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

type Claimer interface {
	Claim(ctx context.Context, workerID string) (*Slice, error)
	Complete(ctx context.Context, sliceID int64, status string) error
}

type Processor interface {
	Process(ctx context.Context, s Slice) error
}

// SimulatedProcessor is the default demo processor. It logs the slice and
// sleeps briefly in proportion to the number of messages, capped at 200ms.
// Password and MaxMessages are recorded so the same wiring can later drive a
// real session.
type SimulatedProcessor struct {
	Password    string
	MaxMessages int64
}

func (p *SimulatedProcessor) Process(ctx context.Context, s Slice) error {
	count := s.MessageCount
	if p.MaxMessages > 0 && count > p.MaxMessages {
		count = p.MaxMessages
	}
	log.Printf("simulated slice: plan=%s user=%s endpoint=%s start=%d count=%d rate=%.2f",
		s.PlanID, s.Username, s.Endpoint, s.MessageStart, count, s.Rate)

	delay := time.Duration(count) * time.Millisecond
	if delay > 200*time.Millisecond {
		delay = 200 * time.Millisecond
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// LiveProcessor is the placeholder for a real FIX/LME session client.
// TODO: wire the in-house session client using Password and MaxMessages.
type LiveProcessor struct {
	Password    string
	MaxMessages int64
}

func (p *LiveProcessor) Process(context.Context, Slice) error {
	return errors.New("worker: live session client not configured")
}

const (
	claimMaxAttempts = 5
	claimRetryBase   = 100 * time.Millisecond
	claimRetryMax    = 2 * time.Second
)

type Runner struct {
	Client       Claimer
	WorkerID     string
	Processor    Processor
	PollInterval time.Duration
	Password     string
	Mode         string
	Sleep        Sleeper // optional; nil uses real context-aware sleeping
}

// Run claims slices until the API returns 204 (no work left), processing and
// completing each one. Claim errors are retried with exponential backoff; a
// processor error marks the slice FAILED and the loop continues with the next
// slice.
func (r *Runner) Run(ctx context.Context) (processed int, err error) {
	for {
		if err := ctx.Err(); err != nil {
			return processed, err
		}

		slice, err := r.claimWithRetry(ctx)
		if err != nil {
			return processed, err
		}
		if slice == nil {
			log.Printf("no more slices; exiting")
			return processed, nil
		}

		if err := r.Processor.Process(ctx, *slice); err != nil {
			log.Printf("process slice %d: %v", slice.ID, err)
			if cerr := r.Client.Complete(ctx, slice.ID, "FAILED"); cerr != nil {
				log.Printf("complete slice %d as FAILED: %v", slice.ID, cerr)
				if ctx.Err() != nil {
					return processed, ctx.Err()
				}
			}
			continue
		}

		if err := r.Client.Complete(ctx, slice.ID, "DONE"); err != nil {
			return processed, fmt.Errorf("worker: complete slice %d as DONE: %w", slice.ID, err)
		}
		processed++
	}
}

func (r *Runner) claimWithRetry(ctx context.Context) (*Slice, error) {
	var lastErr error
	for attempt := 0; attempt < claimMaxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		slice, err := r.Client.Claim(ctx, r.WorkerID)
		if err == nil {
			return slice, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt == claimMaxAttempts-1 {
			break
		}
		backoff := r.backoff(attempt)
		log.Printf("claim slice failed (attempt %d/%d): %v; retrying in %s",
			attempt+1, claimMaxAttempts, err, backoff)
		if err := r.sleep(ctx, backoff); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("worker: claim slice failed after %d attempts: %w", claimMaxAttempts, lastErr)
}

func (r *Runner) backoff(attempt int) time.Duration {
	d := claimRetryBase
	for i := 0; i < attempt && d < claimRetryMax; i++ {
		d *= 2
	}
	if d > claimRetryMax {
		d = claimRetryMax
	}
	return d
}

func (r *Runner) sleep(ctx context.Context, d time.Duration) error {
	if r.Sleep != nil {
		return r.Sleep(ctx, d)
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
