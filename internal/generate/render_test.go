package generate

import (
	"errors"
	"strings"
	"testing"

	"example.com/loadtest/internal/model"
)

func TestRenderFixesAllPlaceholders(t *testing.T) {
	tmpl := model.Template{Body: "35=D\x0111={ClOrdID}\x0155={Symbol}"}
	rules := map[string]model.Rule{
		"ClOrdID": {Type: "seq", Params: map[string]any{"prefix": "O", "start": 1.0, "step": 1.0}},
		"Symbol":  {Type: "choice", Params: map[string]any{"values": []any{"ALI", "CUP"}}},
	}
	msg, err := Render(tmpl, rules, Context{Seed: 7, Index: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(msg, "{") {
		t.Fatalf("unreplaced: %s", msg)
	}
	if !strings.HasPrefix(msg, "35=D\x0111=O") {
		t.Fatalf("got %q", msg)
	}
}

func TestRenderUnmatchedPlaceholderReturnsError(t *testing.T) {
	tmpl := model.Template{Body: "35=D\x0111={Missing}"}
	_, err := Render(tmpl, map[string]model.Rule{}, Context{Seed: 1}, nil)
	if err == nil {
		t.Fatal("expected error for unmatched placeholder")
	}
	if !strings.Contains(err.Error(), `unmatched placeholder "Missing"`) {
		t.Fatalf("got error %q", err)
	}
}

func TestRenderNilRuleValueReturnsError(t *testing.T) {
	tmpl := model.Template{Body: "35=D\x0155={Symbol}"}
	cases := []struct {
		name string
		rule model.Rule
	}{
		{"lookup with nil catalog", model.Rule{Type: "lookup", Params: map[string]any{"instrument": "AAPL", "field": "ticker"}}},
		{"unknown rule type", model.Rule{Type: "bogus", Params: map[string]any{}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Render(tmpl, map[string]model.Rule{"Symbol": c.rule}, Context{}, nil)
			if err == nil {
				t.Fatal("expected error for nil rule value")
			}
			if !strings.Contains(err.Error(), `placeholder "Symbol" produced no value`) {
				t.Fatalf("got error %q", err)
			}
		})
	}
}

func TestRenderBinary(t *testing.T) {
	tmpl := model.Template{Body: "0102{OrderID}0A"}
	rules := map[string]model.Rule{
		"OrderID": {Type: "seq", Params: map[string]any{"prefix": "X", "start": 5.0, "step": 1.0}},
	}
	msg, err := Render(tmpl, rules, Context{Seed: 3, Index: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if msg != "0102X70A" {
		t.Fatalf("got %q, want %q", msg, "0102X70A")
	}
}

func TestRenderPreservesLiteralText(t *testing.T) {
	tmpl := model.Template{Body: "35=D\x0111={ClOrdID}-SUF\x0155=AAPL"}
	rules := map[string]model.Rule{
		"ClOrdID": {Type: "seq", Params: map[string]any{"prefix": "O", "start": 1.0, "step": 1.0}},
	}
	msg, err := Render(tmpl, rules, Context{Seed: 1, Index: 0}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if msg != "35=D\x0111=O1-SUF\x0155=AAPL" {
		t.Fatalf("got %q", msg)
	}
}

func TestRenderUsesPlaceholderAsFieldWhenUnset(t *testing.T) {
	tmpl := model.Template{Body: "38={Qty}"}
	unset := map[string]model.Rule{
		"Qty": {Type: "int_range", Params: map[string]any{"min": 1.0, "max": 1000000.0}},
	}
	explicit := map[string]model.Rule{
		"Qty": {Field: "Qty", Type: "int_range", Params: map[string]any{"min": 1.0, "max": 1000000.0}},
	}
	ctx := Context{Seed: 42, Shard: 1, Index: 9}
	a, err := Render(tmpl, unset, ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(tmpl, explicit, ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("field inference mismatch: %q != %q", a, b)
	}
}

func TestRenderParseErrorReturnsError(t *testing.T) {
	tmpl := model.Template{Body: "35=D\x0111={ClOrdID"}
	_, err := Render(tmpl, map[string]model.Rule{}, Context{}, nil)
	if err == nil {
		t.Fatal("expected parse error")
	}
}

func TestRenderNoReferenceWhenResolverFindsNothing(t *testing.T) {
	tmpl := model.Template{Body: "35=D\x0111={OrigClOrdID}"}
	rules := map[string]model.Rule{
		"OrigClOrdID": {
			Field: "OrigClOrdID",
			Type:  "ref",
			Params: map[string]any{
				"ref_field":       "ClOrdID",
				"template_id":     "neworder",
				"mode":            "previous",
				"fallback_prefix": "FB",
				"fallback_start":  1.0,
				"fallback_step":   1.0,
			},
		},
	}
	noPrior := func(Context, string, string, string, int64) (any, bool) { return nil, false }
	if _, err := Render(tmpl, rules, Context{Ref: noPrior}, nil); !errors.Is(err, ErrNoReference) {
		t.Fatalf("Render with resolver = %v, want ErrNoReference", err)
	}
	got, err := Render(tmpl, rules, Context{Ref: noPrior, AllowFallback: true}, nil)
	if err != nil {
		t.Fatalf("preview Render with resolver: %v", err)
	}
	if got != "35=D\x0111=FB1" {
		t.Fatalf("preview Render with resolver = %q, want fallback FB1", got)
	}

	got, err = Render(tmpl, rules, Context{Index: 0}, nil)
	if err != nil {
		t.Fatalf("preview Render: %v", err)
	}
	if got != "35=D\x0111=FB1" {
		t.Fatalf("preview Render = %q, want fallback FB1", got)
	}
}
