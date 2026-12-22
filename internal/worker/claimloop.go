package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/lme"
	"example.com/loadtest/internal/model"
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

// LiveProcessor drives real binary (LME) sessions. It loads the run's message
// mix, templates and rules from the API, filters the mix to the slice's
// protocol, and sends the slice's deterministic message range through a
// session leased from the worker user.
type LiveProcessor struct {
	MaxMessages       int64
	Client            *ClaimClient
	PublicKeyPEM      []byte
	DialTimeout       time.Duration
	LogonTimeout      time.Duration
	HeartbeatInterval time.Duration
	Now               func() time.Time

	mu      sync.Mutex
	configs map[string]*liveMixConfig
}

type liveMixConfig struct {
	mix       model.Mix
	templates map[string]model.Template
	rules     map[string]map[string]model.Rule
	catalog   generate.Catalog
}

func (p *LiveProcessor) Process(ctx context.Context, s Slice, u WorkerCred) error {
	if normalizeWorkerProtocol(s.Protocol) != "bin" {
		return fmt.Errorf("worker: live session client not configured for protocol %q", s.Protocol)
	}
	if p.Client == nil {
		return errors.New("worker: live binary session requires an API client")
	}
	if s.PlanID == "" {
		return fmt.Errorf("worker: slice %d has no mix id", s.ID)
	}

	cfg, err := p.load(ctx, s.PlanID)
	if err != nil {
		return err
	}
	filtered := filterMixProtocol(cfg.mix, cfg.templates, "bin")
	if len(filtered.Items) == 0 {
		return fmt.Errorf("worker: mix %s has no binary messages", s.PlanID)
	}

	count := s.MessageCount
	if p.MaxMessages > 0 && count > p.MaxMessages {
		count = p.MaxMessages
	}
	if count <= 0 {
		return nil
	}
	// The slice does not carry the planned shard index; the per-shard seed and
	// message range already make generation unique and reproducible, so use a
	// stable shard component.
	shard := model.Shard{
		RunID:      s.RunID,
		ID:         0,
		StartIndex: s.MessageStart,
		Count:      count,
		Rate:       s.Rate,
		Seed:       s.Seed,
	}
	render := MixRenderer(shard, filtered, cfg.templates, cfg.rules, cfg.catalog)

	compID := strings.TrimSpace(u.SenderCompID)
	if compID == "" {
		compID = strings.TrimSpace(u.Name)
	}
	if compID == "" {
		return fmt.Errorf("worker: binary user %s has no CompID", u.ID)
	}

	session, err := lme.Dial(ctx, lme.Config{
		Endpoint:          u.Endpoint,
		CompID:            compID,
		Password:          u.Password,
		PublicKeyPEM:      p.PublicKeyPEM,
		HeartbeatInterval: p.HeartbeatInterval,
		DialTimeout:       p.DialTimeout,
		LogonTimeout:      p.LogonTimeout,
		Now:               p.Now,
	})
	if err != nil {
		return fmt.Errorf("worker: binary logon to %s: %w", u.Endpoint, err)
	}
	defer session.Close()

	var scheduler *Scheduler
	if shard.Rate > 0 {
		scheduler = NewScheduler(ConstantProfile(shard.Rate), RealClock{})
	}
	drv := &Driver{
		Shard:      shard,
		Session:    &liveSession{session},
		Scheduler:  scheduler,
		Render:     render,
		MaxRetries: 2,
		Sink: func(level, msg string) {
			if level == "error" || level == "warn" {
				log.Printf("%s", msg)
			}
		},
	}
	sent, err := drv.Run(ctx)
	if err != nil {
		return err
	}
	if sent < shard.Count {
		log.Printf("worker: slice %d sent %d of %d messages (%d skipped: no prior reference)",
			s.ID, sent, shard.Count, shard.Count-sent)
	}
	return nil
}

func (p *LiveProcessor) load(ctx context.Context, mixID string) (*liveMixConfig, error) {
	p.mu.Lock()
	cfg := p.configs[mixID]
	p.mu.Unlock()
	if cfg != nil {
		return cfg, nil
	}

	mix, err := p.Client.GetMix(ctx, mixID)
	if err != nil {
		return nil, fmt.Errorf("worker: load mix %s: %w", mixID, err)
	}
	templates := make(map[string]model.Template, len(mix.Items))
	rules := make(map[string]map[string]model.Rule, len(mix.Items))
	for _, item := range mix.Items {
		if _, ok := templates[item.TemplateID]; ok {
			continue
		}
		tmpl, err := p.Client.GetTemplate(ctx, item.TemplateID)
		if err != nil {
			return nil, fmt.Errorf("worker: load template %s: %w", item.TemplateID, err)
		}
		templates[tmpl.ID] = tmpl
		rs, err := p.Client.ListRules(ctx, tmpl.ID)
		if err != nil {
			return nil, fmt.Errorf("worker: load rules for %s: %w", tmpl.ID, err)
		}
		byField := make(map[string]model.Rule, len(rs))
		for _, r := range rs {
			byField[r.Field] = r
		}
		rules[tmpl.ID] = byField
	}

	cfg = &liveMixConfig{mix: mix, templates: templates, rules: rules}
	p.mu.Lock()
	if p.configs == nil {
		p.configs = make(map[string]*liveMixConfig)
	}
	p.configs[mixID] = cfg
	p.mu.Unlock()
	return cfg, nil
}

func filterMixProtocol(mix model.Mix, templates map[string]model.Template, protocol string) model.Mix {
	out := model.Mix{ID: mix.ID, Name: mix.Name}
	for _, item := range mix.Items {
		tmpl, ok := templates[item.TemplateID]
		if !ok {
			continue
		}
		if normalizeWorkerProtocol(tmpl.Protocol) == protocol {
			out.Items = append(out.Items, item)
		}
	}
	return out
}

func normalizeWorkerProtocol(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fix":
		return "fix"
	case "lme", "bin":
		return "bin"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// liveSession adapts the LME session to the driver's Session interface,
// translating its disconnect sentinel.
type liveSession struct {
	s *lme.Session
}

func (l *liveSession) Send(msg string) error {
	err := l.s.Send(msg)
	if errors.Is(err, lme.ErrDisconnected) {
		return ErrDisconnected
	}
	return err
}

func (l *liveSession) Reconnect(ctx context.Context) error {
	err := l.s.Reconnect(ctx)
	if errors.Is(err, lme.ErrDisconnected) {
		return ErrDisconnected
	}
	return err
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
