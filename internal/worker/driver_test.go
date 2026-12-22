package worker

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/model"
)

// readyClock advances virtual time by the requested duration and immediately
// signals readiness, so Scheduler.Wait never blocks on wall-clock time.
type readyClock struct {
	now time.Time
}

func newReadyClock() *readyClock { return &readyClock{now: time.Unix(0, 0)} }

func (c *readyClock) Now() time.Time { return c.now }

func (c *readyClock) After(d time.Duration) <-chan time.Time {
	c.now = c.now.Add(d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}

type fakeSession struct {
	mu           sync.Mutex
	messages     []string
	sendErrs     []error // consumed one per Send; exhausted entries mean success
	alwaysErr    error   // returned from every Send when set
	sendCalls    int
	reconnects   int
	reconnectErr error
}

func (s *fakeSession) Send(msg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sendCalls++
	s.messages = append(s.messages, msg)
	if s.alwaysErr != nil {
		return s.alwaysErr
	}
	if len(s.sendErrs) > 0 {
		err := s.sendErrs[0]
		s.sendErrs = s.sendErrs[1:]
		return err
	}
	return nil
}

func (s *fakeSession) Reconnect(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconnects++
	return s.reconnectErr
}

func newTestDriver(sess Session, shard model.Shard, render RenderFunc) *Driver {
	return &Driver{
		Shard:     shard,
		Session:   sess,
		Scheduler: NewScheduler(ConstantProfile(1000), newReadyClock()),
		Render:    render,
	}
}

func TestDriverSendsAllRendered(t *testing.T) {
	sess := &fakeSession{}
	d := newTestDriver(sess, model.Shard{StartIndex: 0, Count: 5}, func(i int64) (string, error) {
		return fmt.Sprintf("m-%d", i), nil
	})

	sent, err := d.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sent != 5 {
		t.Fatalf("sent=%d, want 5", sent)
	}
	if len(sess.messages) != 5 {
		t.Fatalf("messages=%d, want 5", len(sess.messages))
	}
	for i, got := range sess.messages {
		want := fmt.Sprintf("m-%d", i)
		if got != want {
			t.Fatalf("message[%d]=%q, want %q", i, got, want)
		}
	}
}

func TestDriverRateLimited(t *testing.T) {
	clk := newReadyClock()
	sess := &fakeSession{}
	d := &Driver{
		Shard:     model.Shard{StartIndex: 0, Count: 10},
		Session:   sess,
		Scheduler: NewScheduler(ConstantProfile(10), clk),
		Render:    func(int64) (string, error) { return "x", nil },
	}

	start := clk.Now()
	sent, err := d.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sent != 10 {
		t.Fatalf("sent=%d, want 10", sent)
	}
	if elapsed := clk.Now().Sub(start); elapsed < 900*time.Millisecond {
		t.Fatalf("elapsed=%v, want >=900ms at 10 msg/s", elapsed)
	}
}

func TestDriverReconnectsOnDisconnect(t *testing.T) {
	sess := &fakeSession{sendErrs: []error{ErrDisconnected}}
	var sleeps []time.Duration
	d := newTestDriver(sess, model.Shard{StartIndex: 0, Count: 1}, func(int64) (string, error) {
		return "x", nil
	})
	d.MaxRetries = 3
	d.Sleep = func(_ context.Context, dur time.Duration) error {
		sleeps = append(sleeps, dur)
		return nil
	}

	sent, err := d.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sent != 1 {
		t.Fatalf("sent=%d, want 1", sent)
	}
	if sess.reconnects != 1 {
		t.Fatalf("reconnects=%d, want 1", sess.reconnects)
	}
	if sess.sendCalls != 2 {
		t.Fatalf("sendCalls=%d, want 2 (fail then retry)", sess.sendCalls)
	}
	if len(sleeps) != 1 {
		t.Fatalf("sleeps=%v, want one backoff", sleeps)
	}
	if sleeps[0] <= 0 {
		t.Fatalf("backoff=%v, want positive", sleeps[0])
	}
}

func TestDriverLoopsSendReconnectUntilSuccess(t *testing.T) {
	sess := &fakeSession{sendErrs: []error{ErrDisconnected, ErrDisconnected}}
	var sleeps []time.Duration
	d := newTestDriver(sess, model.Shard{StartIndex: 0, Count: 1}, func(int64) (string, error) {
		return "x", nil
	})
	d.MaxRetries = 3
	d.Sleep = func(_ context.Context, dur time.Duration) error {
		sleeps = append(sleeps, dur)
		return nil
	}

	sent, err := d.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sent != 1 {
		t.Fatalf("sent=%d, want 1", sent)
	}
	if sess.reconnects != 2 {
		t.Fatalf("reconnects=%d, want 2", sess.reconnects)
	}
	if sess.sendCalls != 3 {
		t.Fatalf("sendCalls=%d, want 3", sess.sendCalls)
	}
	if len(sleeps) != 2 {
		t.Fatalf("sleeps=%v, want 2 backoffs", sleeps)
	}
	if sleeps[0] != 50*time.Millisecond || sleeps[1] != 100*time.Millisecond {
		t.Fatalf("backoffs=%v, want [50ms 100ms]", sleeps)
	}
}

func TestDriverReturnsErrorAfterRetries(t *testing.T) {
	sess := &fakeSession{alwaysErr: ErrDisconnected, reconnectErr: ErrDisconnected}
	var sleeps []time.Duration
	var events [][2]string
	d := newTestDriver(sess, model.Shard{StartIndex: 0, Count: 1}, func(int64) (string, error) {
		return "x", nil
	})
	d.MaxRetries = 2
	d.Sleep = func(_ context.Context, dur time.Duration) error {
		sleeps = append(sleeps, dur)
		return nil
	}
	d.Sink = func(level, msg string) {
		events = append(events, [2]string{level, msg})
	}

	sent, err := d.Run(context.Background())
	if sent != 0 {
		t.Fatalf("sent=%d, want 0", sent)
	}
	if !errors.Is(err, ErrDisconnected) {
		t.Fatalf("err=%v, want ErrDisconnected", err)
	}
	if sess.reconnects != 2 {
		t.Fatalf("reconnects=%d, want MaxRetries=2", sess.reconnects)
	}
	if sess.sendCalls != 3 {
		t.Fatalf("sendCalls=%d, want MaxRetries+1=3", sess.sendCalls)
	}
	if !strings.Contains(err.Error(), "attempt") {
		t.Fatalf("err=%q, want attempt context", err)
	}
	if len(sleeps) != 2 {
		t.Fatalf("sleeps=%v, want 2 backoffs", sleeps)
	}
	if sleeps[0] != 50*time.Millisecond || sleeps[1] != 100*time.Millisecond {
		t.Fatalf("backoffs=%v, want [50ms 100ms]", sleeps)
	}
	var sawError bool
	for _, e := range events {
		if e[0] == "error" {
			sawError = true
		}
	}
	if !sawError {
		t.Fatalf("events=%v, want an error event", events)
	}
}

func TestDriverReturnsSendError(t *testing.T) {
	wantErr := errors.New("boom")
	sess := &fakeSession{alwaysErr: wantErr}
	var events [][2]string
	d := newTestDriver(sess, model.Shard{StartIndex: 0, Count: 1}, func(int64) (string, error) {
		return "x", nil
	})
	d.Sink = func(level, msg string) {
		events = append(events, [2]string{level, msg})
	}

	sent, err := d.Run(context.Background())
	if sent != 0 {
		t.Fatalf("sent=%d, want 0", sent)
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("err=%v, want %v", err, wantErr)
	}
	if !strings.Contains(err.Error(), "send") {
		t.Fatalf("err=%q, want send phase context", err)
	}
	if len(events) == 0 || events[0][0] != "error" {
		t.Fatalf("events=%v, want error event", events)
	}
}

func TestMixRenderer(t *testing.T) {
	shard := model.Shard{ID: 2, Seed: 7}
	mix := model.Mix{ID: "mix", Items: []model.MixItem{{TemplateID: "t1", Weight: 1}}}
	templates := map[string]model.Template{
		"t1": {ID: "t1", Body: "11={ClOrdID}"},
	}
	rules := map[string]map[string]model.Rule{
		"t1": {
			"ClOrdID": {Type: "seq", Params: map[string]any{"prefix": "O", "start": 1.0, "step": 1.0}},
		},
	}

	render := MixRenderer(shard, mix, templates, rules, generate.Catalog(nil))

	got, err := render(3)
	if err != nil {
		t.Fatalf("render(3): %v", err)
	}
	if got != "11=O4" {
		t.Fatalf("render(3)=%q, want %q", got, "11=O4")
	}

	again, err := render(3)
	if err != nil {
		t.Fatalf("render(3) again: %v", err)
	}
	if again != got {
		t.Fatalf("render not deterministic: %q != %q", again, got)
	}
}

func TestMixRendererResolvesPriorOrderClOrdID(t *testing.T) {
	shard := model.Shard{ID: 2, Seed: 7, StartIndex: 0}
	mix := model.Mix{ID: "mix", Items: []model.MixItem{
		{TemplateID: "neworder", Weight: 1},
		{TemplateID: "cancel", Weight: 1},
	}}
	templates := map[string]model.Template{
		"neworder": {ID: "neworder", Body: "35=D\x0111={ClOrdID}\x01"},
		"cancel":   {ID: "cancel", Body: "35=F\x0111={ClOrdID}\x0141={OrigClOrdID}\x01"},
	}
	rules := map[string]map[string]model.Rule{
		"neworder": {
			"ClOrdID": {Type: "seq", Params: map[string]any{"prefix": "ORD", "start": 1.0, "step": 1.0}},
		},
		"cancel": {
			"ClOrdID": {Type: "seq", Params: map[string]any{"prefix": "CXL", "start": 1.0, "step": 1.0}},
			"OrigClOrdID": {Type: "ref", Params: map[string]any{
				"ref_field":       "ClOrdID",
				"template_id":     "neworder",
				"mode":            "previous",
				"fallback_prefix": "FB",
				"fallback_start":  1.0,
				"fallback_step":   1.0,
			}},
		},
	}

	render := MixRenderer(shard, mix, templates, rules, generate.Catalog(nil))

	var cancelIdx int64 = -1
	var want string
	firstOrder := int64(-1)
	for i := int64(0); i < 100000 && cancelIdx < 0; i++ {
		tid, err := generate.SelectTemplate(mix, generate.Context{Seed: shard.Seed, Shard: shard.ID, Index: i})
		if err != nil {
			t.Fatal(err)
		}
		if tid == "neworder" {
			if firstOrder < 0 {
				firstOrder = i
			}
			continue
		}
		if firstOrder < 0 {
			continue
		}
		cancelIdx = i
		for j := i - 1; j >= 0; j-- {
			jtid, err := generate.SelectTemplate(mix, generate.Context{Seed: shard.Seed, Shard: shard.ID, Index: j})
			if err != nil {
				t.Fatal(err)
			}
			if jtid == "neworder" {
				want = "ORD" + strconv.FormatInt(j+1, 10)
				break
			}
		}
	}
	if cancelIdx < 0 || want == "" {
		t.Fatalf("could not find a cancel index after an order (cancel=%d want=%q)", cancelIdx, want)
	}

	msg, err := render(cancelIdx)
	if err != nil {
		t.Fatalf("render(%d): %v", cancelIdx, err)
	}
	if !strings.Contains(msg, "\x0141="+want+"\x01") {
		t.Fatalf("render(%d)=%q, want tag 41=%s from nearest prior order", cancelIdx, msg, want)
	}
	if strings.Contains(msg, "\x0141=FB") {
		t.Fatalf("render(%d)=%q used fallback instead of resolver", cancelIdx, msg)
	}

	again, err := render(cancelIdx)
	if err != nil {
		t.Fatalf("render(%d) again: %v", cancelIdx, err)
	}
	if again != msg {
		t.Fatalf("render not deterministic: %q != %q", again, msg)
	}
}

func TestDriverContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	sess := &fakeSession{}
	rendered := 0
	d := newTestDriver(sess, model.Shard{StartIndex: 0, Count: 5}, func(int64) (string, error) {
		rendered++
		return "x", nil
	})

	sent, err := d.Run(ctx)
	if sent != 0 {
		t.Fatalf("sent=%d, want 0", sent)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v, want context.Canceled", err)
	}
	if len(sess.messages) != 0 {
		t.Fatalf("messages=%v, want none", sess.messages)
	}
	if rendered != 0 {
		t.Fatalf("rendered=%d, want 0", rendered)
	}
}

func TestDriverSkipsMessagesWithoutReference(t *testing.T) {
	sess := &fakeSession{}
	d := newTestDriver(sess, model.Shard{StartIndex: 0, Count: 5}, func(i int64) (string, error) {
		if i == 2 {
			return "", generate.ErrNoReference
		}
		return fmt.Sprintf("m-%d", i), nil
	})

	sent, err := d.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sent != 4 {
		t.Fatalf("sent=%d, want 4", sent)
	}
	want := []string{"m-0", "m-1", "m-3", "m-4"}
	if len(sess.messages) != len(want) {
		t.Fatalf("messages=%v, want %v", sess.messages, want)
	}
	for i, got := range sess.messages {
		if got != want[i] {
			t.Fatalf("message[%d]=%q, want %q", i, got, want[i])
		}
	}
}
