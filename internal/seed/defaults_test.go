package seed

import (
	"context"
	"strings"
	"testing"

	"example.com/loadtest/internal/adapter"
	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
)

type fakeStore struct {
	templates map[string]store.TemplateRecord
	rules     map[string][]store.RuleRecord
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		templates: map[string]store.TemplateRecord{},
		rules:     map[string][]store.RuleRecord{},
	}
}

func (f *fakeStore) GetTemplate(_ context.Context, id string) (store.TemplateRecord, error) {
	t, ok := f.templates[id]
	if !ok {
		return store.TemplateRecord{}, store.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) CreateTemplate(_ context.Context, t store.TemplateRecord) error {
	f.templates[t.ID] = t
	return nil
}

func (f *fakeStore) ListRules(_ context.Context, templateID string) ([]store.RuleRecord, error) {
	return append([]store.RuleRecord(nil), f.rules[templateID]...), nil
}

func (f *fakeStore) CreateRule(_ context.Context, r store.RuleRecord) error {
	f.rules[r.TemplateID] = append(f.rules[r.TemplateID], r)
	return nil
}

func TestLoadDefaultsIdempotent(t *testing.T) {
	fs := newFakeStore()
	ctx := context.Background()

	wantMessages := len(defaults())
	wantRules := 0
	for _, m := range defaults() {
		wantRules += len(m.Rules)
	}

	gotMessages, gotRules, err := LoadDefaults(ctx, fs)
	if err != nil {
		t.Fatalf("LoadDefaults: %v", err)
	}
	if gotMessages != wantMessages || gotRules != wantRules {
		t.Fatalf("first seed = %d messages, %d rules; want %d, %d", gotMessages, gotRules, wantMessages, wantRules)
	}

	gotMessages, gotRules, err = LoadDefaults(ctx, fs)
	if err != nil {
		t.Fatalf("LoadDefaults (second): %v", err)
	}
	if gotMessages != 0 || gotRules != 0 {
		t.Fatalf("second seed created %d messages, %d rules; want 0, 0", gotMessages, gotRules)
	}
	if len(fs.templates) != wantMessages {
		t.Fatalf("templates = %d, want %d", len(fs.templates), wantMessages)
	}
	total := 0
	for _, rs := range fs.rules {
		total += len(rs)
	}
	if total != wantRules {
		t.Fatalf("rules = %d, want %d", total, wantRules)
	}
}

func TestDefaultsRenderAndValidate(t *testing.T) {
	for _, msg := range defaults() {
		rules := make(map[string]model.Rule, len(msg.Rules))
		for _, r := range msg.Rules {
			rules[r.Field] = model.Rule{ID: "r-" + r.Field, TemplateID: msg.ID, Field: r.Field, Type: r.Type, Params: r.Params}
		}
		tmpl := model.Template{ID: msg.ID, Name: msg.Name, Protocol: msg.Protocol, Body: msg.Body}

		for _, index := range []int64{0, 5, 1000} {
			rendered, err := generate.Render(tmpl, rules, generate.Context{Seed: 7, Index: index}, nil)
			if err != nil {
				t.Fatalf("%s index %d: render: %v", msg.Name, index, err)
			}
			if strings.Contains(rendered, "{") {
				t.Fatalf("%s index %d: unreplaced placeholder in %q", msg.Name, index, rendered)
			}
			if err := adapter.Validate(msg.Protocol, rendered); err != nil {
				t.Fatalf("%s index %d: validate %q: %v", msg.Name, index, rendered, err)
			}
		}
	}
}

func TestDefaultsRuleCoverage(t *testing.T) {
	for _, msg := range defaults() {
		if err := checkRuleCoverage(msg); err != nil {
			t.Fatalf("%s: %v", msg.Name, err)
		}
	}
}

func TestCheckRuleCoverageMissing(t *testing.T) {
	msg := message{
		ID: "x", Name: "Broken", Protocol: "fix",
		Body:  "35=D\x0111={ClOrdID}\x0155={Symbol}",
		Rules: []rule{{Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "O", "start": 1, "step": 1}}},
	}
	if err := checkRuleCoverage(msg); err == nil {
		t.Fatal("expected missing-rule error for Symbol")
	}
}
