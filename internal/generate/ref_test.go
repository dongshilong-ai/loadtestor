package generate

import (
	"errors"
	"strconv"
	"testing"

	"example.com/loadtest/internal/model"
)

const (
	refTestSeed  int64 = 11
	refTestShard       = 0
)

func refTestMix() model.Mix {
	return model.Mix{Items: []model.MixItem{
		{TemplateID: "neworder", Weight: 1},
		{TemplateID: "cancel", Weight: 1},
	}}
}

func refTestRules() map[string]map[string]model.Rule {
	return map[string]map[string]model.Rule{
		"neworder": {
			"ClOrdID": {Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "ORD", "start": float64(1), "step": float64(1)}},
		},
		"cancel": {
			"ClOrdID":     {Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "CXL", "start": float64(1), "step": float64(1)}},
			"OrigClOrdID": {Field: "OrigClOrdID", Type: "ref", Params: map[string]any{"ref_field": "ClOrdID", "template_id": "neworder", "mode": "previous"}},
		},
	}
}

func findTemplateIndex(t *testing.T, mix model.Mix, templateID string, from int64) int64 {
	t.Helper()
	for i := from; i < from+100000; i++ {
		tid, err := SelectTemplate(mix, Context{Seed: refTestSeed, Shard: refTestShard, Index: i})
		if err != nil {
			t.Fatal(err)
		}
		if tid == templateID {
			return i
		}
	}
	t.Fatalf("no index selecting template %q from %d", templateID, from)
	return 0
}

// cancelAfterOrder returns an index that selects "cancel" and has at least one
// earlier index selecting "neworder".
func cancelAfterOrder(t *testing.T, mix model.Mix) int64 {
	t.Helper()
	firstOrder := findTemplateIndex(t, mix, "neworder", 0)
	return findTemplateIndex(t, mix, "cancel", firstOrder+1)
}

func ordValue(index int64) string {
	return "ORD" + strconv.FormatInt(index+1, 10)
}

func TestApplyRuleRefFallback(t *testing.T) {
	r := model.Rule{
		Field: "OrigClOrdID",
		Type:  "ref",
		Params: map[string]any{
			"fallback_prefix": "ORD",
			"fallback_start":  float64(1),
			"fallback_step":   float64(1),
		},
	}
	if got := ApplyRule(r, Context{Index: 3}, nil); got != "ORD4" {
		t.Fatalf("got %v, want ORD4", got)
	}

	noFallback := model.Rule{Field: "OrigClOrdID", Type: "ref", Params: map[string]any{}}
	if got := ApplyRule(noFallback, Context{Index: 3}, nil); !errors.Is(got.(error), ErrNoReference) {
		t.Fatalf("got %v, want ErrNoReference without fallback", got)
	}
}

func TestApplyRuleRefFallbackEmptyPrefix(t *testing.T) {
	r := model.Rule{
		Field: "OrigClOrdID",
		Type:  "ref",
		Params: map[string]any{
			"fallback_prefix": "",
			"fallback_start":  float64(1000000000),
			"fallback_step":   float64(1),
		},
	}
	if got := ApplyRule(r, Context{Index: 2}, nil); got != "1000000002" {
		t.Fatalf("got %v, want 1000000002", got)
	}
}

func TestMixResolverPrevious(t *testing.T) {
	mix := refTestMix()
	resolver := NewMixResolver(mix, nil, refTestRules(), nil, refTestSeed, refTestShard, 0)
	idx := cancelAfterOrder(t, mix)

	var want string
	for i := idx - 1; i >= 0; i-- {
		tid, err := SelectTemplate(mix, Context{Seed: refTestSeed, Shard: refTestShard, Index: i})
		if err != nil {
			t.Fatal(err)
		}
		if tid == "neworder" {
			want = ordValue(i)
			break
		}
	}
	if want == "" {
		t.Fatalf("no prior neworder before cancel index %d", idx)
	}

	got, ok := resolver(Context{Seed: refTestSeed, Shard: refTestShard, Index: idx}, "ClOrdID", "neworder", "previous", 1000)
	if !ok {
		t.Fatalf("resolver found no prior order at index %d", idx)
	}
	if got != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}

func TestMixResolverRandom(t *testing.T) {
	mix := refTestMix()
	resolver := NewMixResolver(mix, nil, refTestRules(), nil, refTestSeed, refTestShard, 0)
	idx := cancelAfterOrder(t, mix)

	valid := map[string]bool{}
	for i := int64(0); i < idx; i++ {
		tid, err := SelectTemplate(mix, Context{Seed: refTestSeed, Shard: refTestShard, Index: i})
		if err != nil {
			t.Fatal(err)
		}
		if tid == "neworder" {
			valid[ordValue(i)] = true
		}
	}

	ctx := Context{Seed: refTestSeed, Shard: refTestShard, Index: idx}
	first, ok := resolver(ctx, "ClOrdID", "neworder", "random", 1000)
	if !ok {
		t.Fatalf("resolver found no random prior order at index %d", idx)
	}
	if !valid[first.(string)] {
		t.Fatalf("random value %v is not a prior NewOrder ClOrdID", first)
	}

	second, ok := resolver(ctx, "ClOrdID", "neworder", "random", 1000)
	if !ok {
		t.Fatalf("resolver found no random prior order on second call")
	}
	if first != second {
		t.Fatalf("random not deterministic: %v != %v", first, second)
	}
}

func TestMixResolverRespectsTemplateFilter(t *testing.T) {
	mix := refTestMix()
	resolver := NewMixResolver(mix, nil, refTestRules(), nil, refTestSeed, refTestShard, 0)
	idx := cancelAfterOrder(t, mix)
	ctx := Context{Seed: refTestSeed, Shard: refTestShard, Index: idx}

	if _, ok := resolver(ctx, "ClOrdID", "neworder", "previous", 1000); !ok {
		t.Fatalf("expected a match when filtering to neworder")
	}
	if v, ok := resolver(ctx, "ClOrdID", "bogus", "previous", 1000); ok {
		t.Fatalf("expected no match for unrelated template filter, got %v", v)
	}
}

func TestMixResolverNoPrior(t *testing.T) {
	mix := refTestMix()
	rules := refTestRules()

	resolver := NewMixResolver(mix, nil, rules, nil, refTestSeed, refTestShard, 0)
	if v, ok := resolver(Context{Seed: refTestSeed, Shard: refTestShard, Index: 0}, "ClOrdID", "neworder", "previous", 1000); ok {
		t.Fatalf("expected no prior at index 0, got %v", v)
	}

	floored := NewMixResolver(mix, nil, rules, nil, refTestSeed, refTestShard, 5)
	if v, ok := floored(Context{Seed: refTestSeed, Shard: refTestShard, Index: 5}, "ClOrdID", "neworder", "previous", 1000); ok {
		t.Fatalf("expected no prior at floor, got %v", v)
	}

	refRule := model.Rule{
		Field: "OrigClOrdID",
		Type:  "ref",
		Params: map[string]any{
			"ref_field":       "ClOrdID",
			"template_id":     "neworder",
			"mode":            "previous",
			"fallback_prefix": "FB",
			"fallback_start":  float64(1),
			"fallback_step":   float64(1),
		},
	}
	got := ApplyRule(refRule, Context{Seed: refTestSeed, Shard: refTestShard, Index: 0, Ref: resolver}, nil)
	err, ok := got.(error)
	if !ok || !errors.Is(err, ErrNoReference) {
		t.Fatalf("live generation got %v, want ErrNoReference", got)
	}

	got = ApplyRule(refRule, Context{Seed: refTestSeed, Shard: refTestShard, Index: 0}, nil)
	if got != "FB1" {
		t.Fatalf("preview fallback got %v, want FB1", got)
	}
}
