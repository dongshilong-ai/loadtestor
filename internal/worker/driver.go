package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/model"
)

// ErrDisconnected indicates the session lost its connection to the server and
// must be re-established before more messages can be sent.
var ErrDisconnected = errors.New("worker: disconnected")

// Session is the minimal transport the driver needs. The real in-house FIX/LME
// client is not part of this repository: provide an adapter that implements
// this interface. TODO: wire a concrete Session backed by the in-house client.
type Session interface {
	Send(msg string) error
	Reconnect(ctx context.Context) error
}

// RenderFunc produces the wire message for a single shard index.
type RenderFunc func(index int64) (string, error)

// MixRenderer builds a deterministic RenderFunc from a mix and the per-template
// rules/catalog. Each index is rendered with a generate.Context carrying the
// shard's seed and ID.
func MixRenderer(shard model.Shard, mix model.Mix, templates map[string]model.Template, rulesByTemplate map[string]map[string]model.Rule, catalog generate.Catalog) RenderFunc {
	return func(index int64) (string, error) {
		ctx := generate.Context{Seed: shard.Seed, Shard: shard.ID, Index: index}
		tid, err := generate.SelectTemplate(mix, ctx)
		if err != nil {
			return "", err
		}
		tmpl, ok := templates[tid]
		if !ok {
			return "", fmt.Errorf("worker: template %q not found", tid)
		}
		return generate.Render(tmpl, rulesByTemplate[tid], ctx, catalog)
	}
}

// Sleeper allows injecting backoff waits in tests. A nil Sleeper means real
// (context-aware) sleeping.
type Sleeper func(ctx context.Context, d time.Duration) error

const (
	defaultMaxRetries = 5
	reconnectBase     = 50 * time.Millisecond
	reconnectMax      = 2 * time.Second
)

// Driver sends a shard's rendered messages through a Session, rate-limited by
// Scheduler, reconnecting on ErrDisconnected.
type Driver struct {
	Shard      model.Shard
	Session    Session
	Scheduler  *Scheduler // nil means send without rate limiting
	Render     RenderFunc
	Sink       func(level, msg string) // optional (nil-safe)
	Sleep      Sleeper                 // optional
	MaxRetries int                     // reconnect attempts per send (default 5)
}

// Run sends messages for [StartIndex, EndIndex()), rate-limited. It reconnects
// on ErrDisconnected with exponential backoff and returns the number of
// successfully sent messages along with the first error encountered.
func (d *Driver) Run(ctx context.Context) (int64, error) {
	var sent int64
	for i := d.Shard.StartIndex; i < d.Shard.EndIndex(); i++ {
		if err := ctx.Err(); err != nil {
			return sent, err
		}
		if d.Scheduler != nil {
			if err := d.Scheduler.Wait(ctx); err != nil {
				return sent, err
			}
		}

		msg, err := d.Render(i)
		if err != nil {
			d.sink("error", err.Error())
			return sent, err
		}
		if err := d.send(ctx, msg); err != nil {
			d.sink("error", err.Error())
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// send sends one message, reconnecting and retrying once on ErrDisconnected.
func (d *Driver) send(ctx context.Context, msg string) error {
	err := d.Session.Send(msg)
	if !errors.Is(err, ErrDisconnected) {
		return err
	}
	if rerr := d.reconnect(ctx); rerr != nil {
		return rerr
	}
	err = d.Session.Send(msg)
	if errors.Is(err, ErrDisconnected) {
		return ErrDisconnected
	}
	return err
}

// reconnect attempts up to MaxRetries reconnections with exponential backoff
// (base 50ms, doubling, capped at 2s). Reconnect errors other than
// ErrDisconnected abort immediately.
func (d *Driver) reconnect(ctx context.Context) error {
	attempts := d.MaxRetries
	if attempts <= 0 {
		attempts = defaultMaxRetries
	}
	err := ErrDisconnected
	for attempt := 0; attempt < attempts; attempt++ {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if serr := d.sleep(ctx, d.backoff(attempt)); serr != nil {
			return serr
		}
		err = d.Session.Reconnect(ctx)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrDisconnected) {
			return err
		}
	}
	return err
}

func (d *Driver) backoff(attempt int) time.Duration {
	dur := reconnectBase
	for i := 0; i < attempt && dur < reconnectMax; i++ {
		dur *= 2
	}
	if dur > reconnectMax {
		dur = reconnectMax
	}
	return dur
}

func (d *Driver) sleep(ctx context.Context, dur time.Duration) error {
	if d.Sleep != nil {
		return d.Sleep(ctx, dur)
	}
	timer := time.NewTimer(dur)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (d *Driver) sink(level, msg string) {
	if d.Sink != nil {
		d.Sink(level, msg)
	}
}
