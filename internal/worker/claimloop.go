package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Claimer interface {
	Claim(ctx context.Context, workerID string) (*Slice, error)
	Complete(ctx context.Context, sliceID int64, status string) error
	ClaimUser(ctx context.Context, protocol, workerID string) (*WorkerCred, error)
	ReleaseUser(ctx context.Context, userID, workerID string) error
	ReleaseSlice(ctx context.Context, runID string, sliceID int64, workerID string) error
}

type Processor interface {
	Process(ctx context.Context, s Slice, u WorkerCred) error
}

// SimulatedProcessor is the default demo processor. It logs the slice and the
// leased user (never the password value) and sleeps briefly in proportion to
// the number of messages, capped at 200ms.
type SimulatedProcessor struct {
	MaxMessages int64
}

func (p *SimulatedProcessor) Process(ctx context.Context, s Slice, u WorkerCred) error {
	count := s.MessageCount
	if p.MaxMessages > 0 && count > p.MaxMessages {
		count = p.MaxMessages
	}
	log.Printf("simulated slice: plan=%s user=%s endpoint=%s protocol=%s start=%d count=%d rate=%.2f seed=%d password_bytes=%d",
		s.PlanID, u.Name, u.Endpoint, u.Protocol, s.MessageStart, count, s.Rate, s.Seed, len(u.Password))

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
// TODO: wire the in-house session client using the leased user and MaxMessages.
type LiveProcessor struct {
	MaxMessages int64
}

func (p *LiveProcessor) Process(context.Context, Slice, WorkerCred) error {
	return errors.New("worker: live session client not configured")
}

const (
	claimMaxAttempts    = 5
	claimRetryBase      = 100 * time.Millisecond
	claimRetryMax       = 2 * time.Second
	captureStartDelay   = 200 * time.Millisecond
	captureReadyTimeout = 5 * time.Second
)

// waitForCaptureReady waits until the capture sidecar reports it is running
// tcpdump for the given endpoint. This guarantees the worker and capturer use
// the same endpoint before traffic is sent.
func waitForCaptureReady(ctx context.Context, path, endpoint string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if body, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(body)) == endpoint {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for capture of %s", endpoint)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// publishEndpoint atomically writes the current capture endpoint for the
// sidecar. The file is replaced via rename so the sidecar never reads a partial
// value.
func publishEndpoint(path, endpoint string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".endpoint-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(endpoint + "\n"); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

type Runner struct {
	Client       Claimer
	WorkerID     string
	Processor    Processor
	PollInterval time.Duration
	Password     string
	Mode         string
	Sleep        Sleeper // optional; nil uses real context-aware sleeping
}

// Run claims slices until the API returns 204 (no work left), leasing a
// matching user for each slice's protocol. When no user is available the slice
// is released and the worker exits. Claim errors are retried with exponential
// backoff; a processor error marks the slice FAILED, releases the user and the
// loop continues with the next slice.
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

		protocol := slice.Protocol
		if protocol == "" {
			protocol = "fix"
		}

		cred, err := r.Client.ClaimUser(ctx, protocol, r.WorkerID)
		if err != nil {
			return processed, fmt.Errorf("worker: claim user for protocol %s: %w", protocol, err)
		}
		if cred == nil {
			log.Printf("no available user for protocol %s; releasing slice and exiting", protocol)
			if rerr := r.Client.ReleaseSlice(ctx, slice.RunID, slice.ID, r.WorkerID); rerr != nil {
				log.Printf("release slice %d: %v", slice.ID, rerr)
			}
			return processed, nil
		}

		// Publish the leased endpoint for the capture sidecar so it captures the same
		// target the worker is about to use. When a ready file is configured, wait for
		// the sidecar to confirm tcpdump is running for this endpoint before sending.
		if path := os.Getenv("CAPTURE_ENDPOINT_FILE"); path != "" && cred.Endpoint != "" {
			if werr := publishEndpoint(path, cred.Endpoint); werr != nil {
				log.Printf("publish capture endpoint %q: %v", cred.Endpoint, werr)
			} else if readyPath := os.Getenv("CAPTURE_READY_FILE"); readyPath != "" {
				if rerr := waitForCaptureReady(ctx, readyPath, cred.Endpoint, captureReadyTimeout); rerr != nil {
					log.Printf("capture not ready for %q: %v", cred.Endpoint, rerr)
				}
			} else {
				select {
				case <-time.After(captureStartDelay):
				case <-ctx.Done():
					if rerr := r.Client.ReleaseUser(ctx, cred.ID, r.WorkerID); rerr != nil {
						log.Printf("release user %s: %v", cred.ID, rerr)
					}
					return processed, ctx.Err()
				}
			}
		}

		if err := r.Processor.Process(ctx, *slice, *cred); err != nil {
			log.Printf("process slice %d: %v", slice.ID, err)
			if cerr := r.Client.Complete(ctx, slice.ID, "FAILED"); cerr != nil {
				log.Printf("complete slice %d as FAILED: %v", slice.ID, cerr)
			}
			if rerr := r.Client.ReleaseUser(ctx, cred.ID, r.WorkerID); rerr != nil {
				log.Printf("release user %s: %v", cred.ID, rerr)
			}
			if ctx.Err() != nil {
				return processed, ctx.Err()
			}
			continue
		}

		if err := r.Client.Complete(ctx, slice.ID, "DONE"); err != nil {
			if rerr := r.Client.ReleaseUser(ctx, cred.ID, r.WorkerID); rerr != nil {
				log.Printf("release user %s: %v", cred.ID, rerr)
			}
			return processed, fmt.Errorf("worker: complete slice %d as DONE: %w", slice.ID, err)
		}
		if rerr := r.Client.ReleaseUser(ctx, cred.ID, r.WorkerID); rerr != nil {
			log.Printf("release user %s: %v", cred.ID, rerr)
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
