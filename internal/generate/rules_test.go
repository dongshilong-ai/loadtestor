package generate

import (
	"math"
	"testing"
	"time"

	"example.com/loadtest/internal/model"
)

func TestSeqDeterministic(t *testing.T) {
	r := model.Rule{Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "ORD", "start": float64(1), "step": float64(1)}}
	v1 := ApplyRule(r, Context{Seed: 42, Shard: 1, Index: 10}, nil)
	v2 := ApplyRule(r, Context{Seed: 42, Shard: 1, Index: 10}, nil)
	if v1 != v2 {
		t.Fatalf("%v != %v", v1, v2)
	}
	if v1 != "ORD11" {
		t.Fatalf("got %v", v1)
	}
}

func TestSeqStartStep(t *testing.T) {
	r := model.Rule{Field: "ID", Type: "seq", Params: map[string]any{"prefix": "X", "start": float64(100), "step": float64(5)}}
	if got := ApplyRule(r, Context{Index: 3}, nil); got != "X115" {
		t.Fatalf("got %v, want X115", got)
	}
}

func TestIntRangeBounds(t *testing.T) {
	r := model.Rule{Field: "Qty", Type: "int_range", Params: map[string]any{"min": float64(10), "max": float64(20)}}
	for i := 0; i < 10000; i++ {
		v := ApplyRule(r, Context{Seed: 1, Index: int64(i)}, nil).(int64)
		if v < 10 || v > 20 {
			t.Fatalf("out of bounds: %d", v)
		}
	}
}

func TestIntRangeExtremeBoundsReturnsNil(t *testing.T) {
	cases := []struct {
		name string
		min  float64
		max  float64
	}{
		{"huge span", -1e30, 1e30},
		{"full int64", float64(math.MinInt64), float64(math.MaxInt64)},
		{"positive inf", 0, math.Inf(1)},
		{"negative inf", math.Inf(-1), 10},
		{"nan", math.NaN(), 10},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := model.Rule{Field: "Qty", Type: "int_range", Params: map[string]any{"min": c.min, "max": c.max}}
			got := ApplyRule(r, Context{Seed: 1}, nil)
			if got != nil {
				t.Fatalf("got %v, want nil", got)
			}
		})
	}
}

func TestDecimalRangeBounds(t *testing.T) {
	r := model.Rule{Field: "Price", Type: "decimal_range", Params: map[string]any{"min": float64(10), "max": float64(11), "decimals": float64(2)}}
	for i := 0; i < 10000; i++ {
		v := ApplyRule(r, Context{Seed: 1, Index: int64(i)}, nil).(float64)
		if v < 10 || v > 11 {
			t.Fatalf("out of bounds: %v", v)
		}
		rounded := float64(int64(v*100+0.5)) / 100
		if diff := v - rounded; diff > 1e-9 || diff < -1e-9 {
			t.Fatalf("not rounded to 2 decimals: %v", v)
		}
	}
}

func TestNormalWithinFourSigma(t *testing.T) {
	const mean, std = 100.0, 10.0
	r := model.Rule{Field: "Px", Type: "normal", Params: map[string]any{"mean": mean, "std": std}}
	for i := 0; i < 1000; i++ {
		v := ApplyRule(r, Context{Seed: 7, Index: int64(i)}, nil).(float64)
		if d := v - mean; d > 4*std || d < -4*std {
			t.Fatalf("value %v outside 4 sigma", v)
		}
	}
}

func TestChoiceMembership(t *testing.T) {
	values := []any{"BUY", "SELL"}
	r := model.Rule{Field: "side", Type: "choice", Params: map[string]any{"values": values}}
	for i := 0; i < 1000; i++ {
		v := ApplyRule(r, Context{Seed: 3, Index: int64(i)}, nil).(string)
		if v != "BUY" && v != "SELL" {
			t.Fatalf("unexpected choice %q", v)
		}
	}
}

func TestWeightedDistribution(t *testing.T) {
	r := model.Rule{Field: "side", Type: "weighted", Params: map[string]any{"values": map[string]any{"A": 3.0, "B": 1.0}}}
	counts := map[string]int{}
	for i := 0; i < 10000; i++ {
		v := ApplyRule(r, Context{Seed: 1, Index: int64(i)}, nil).(string)
		counts[v]++
	}
	if counts["A"] < 7000 || counts["A"] > 8000 {
		t.Fatalf("A=%d", counts["A"])
	}
	if counts["A"]+counts["B"] != 10000 {
		t.Fatalf("counts=%v", counts)
	}
}

func TestLookup(t *testing.T) {
	r := model.Rule{Field: "tickSize", Type: "lookup", Params: map[string]any{"instrument": "ALI", "field": "tickSize"}}
	catalog := Catalog{"ALI": {"tickSize": 0.5}}
	if got := ApplyRule(r, Context{}, catalog); got != 0.5 {
		t.Fatalf("got %v, want 0.5", got)
	}
}

func TestLookupMissingReturnsNil(t *testing.T) {
	r := model.Rule{Field: "tickSize", Type: "lookup", Params: map[string]any{"instrument": "NOPE", "field": "tickSize"}}
	if got := ApplyRule(r, Context{}, Catalog{"ALI": {"tickSize": 0.5}}); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestDeterminismSameInputs(t *testing.T) {
	r := model.Rule{Field: "Qty", Type: "int_range", Params: map[string]any{"min": float64(1), "max": float64(1000000)}}
	ctx := Context{Seed: 99, Shard: 2, Index: 12345}
	if a, b := ApplyRule(r, ctx, nil), ApplyRule(r, ctx, nil); a != b {
		t.Fatalf("%v != %v", a, b)
	}
}

func TestDifferentIndexVaries(t *testing.T) {
	r := model.Rule{Field: "Qty", Type: "int_range", Params: map[string]any{"min": float64(1), "max": float64(1 << 40)}}
	a := ApplyRule(r, Context{Seed: 1, Index: 1}, nil)
	b := ApplyRule(r, Context{Seed: 1, Index: 2}, nil)
	if a == b {
		t.Fatalf("expected different values, got %v", a)
	}
}

func TestUnknownTypeReturnsNil(t *testing.T) {
	r := model.Rule{Field: "x", Type: "bogus", Params: map[string]any{}}
	if got := ApplyRule(r, Context{}, nil); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestMissingParamsReturnsNil(t *testing.T) {
	r := model.Rule{Field: "x", Type: "int_range", Params: map[string]any{}}
	if got := ApplyRule(r, Context{}, nil); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestTimestamp(t *testing.T) {
	r := model.Rule{Field: "ts", Type: "timestamp", Params: map[string]any{}}
	before := time.Now().UTC()
	got := ApplyRule(r, Context{}, nil)
	after := time.Now().UTC()
	s, ok := got.(string)
	if !ok {
		t.Fatalf("got %T, want string", got)
	}
	ts, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	if ts.Before(before.Add(-time.Second)) || ts.After(after.Add(time.Second)) {
		t.Fatalf("timestamp %v outside window", ts)
	}
}
