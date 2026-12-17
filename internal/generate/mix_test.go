package generate

import (
	"testing"

	"example.com/loadtest/internal/model"
)

func TestSelectTemplateDeterministic(t *testing.T) {
	m := model.Mix{Items: []model.MixItem{
		{TemplateID: "A", Weight: 3},
		{TemplateID: "B", Weight: 1},
	}}
	ctx := Context{Seed: 7, Shard: 2, Index: 123}
	first, err := SelectTemplate(m, ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := SelectTemplate(m, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("%q != %q", first, second)
	}
	if first != "A" && first != "B" {
		t.Fatalf("unexpected id %q", first)
	}
}

func TestSelectTemplateDistribution(t *testing.T) {
	m := model.Mix{Items: []model.MixItem{
		{TemplateID: "A", Weight: 3},
		{TemplateID: "B", Weight: 1},
	}}
	counts := map[string]int{}
	for i := 0; i < 10000; i++ {
		id, err := SelectTemplate(m, Context{Seed: 1, Index: int64(i)})
		if err != nil {
			t.Fatal(err)
		}
		counts[id]++
	}
	if counts["A"] < 7000 || counts["A"] > 8000 {
		t.Fatalf("A=%d, counts=%v", counts["A"], counts)
	}
	if counts["A"]+counts["B"] != 10000 {
		t.Fatalf("counts=%v", counts)
	}
}

func TestSelectTemplateEmptyReturnsError(t *testing.T) {
	if _, err := SelectTemplate(model.Mix{}, Context{}); err == nil {
		t.Fatal("expected error for empty mix")
	}
}

func TestSelectTemplateNonPositiveTotalReturnsError(t *testing.T) {
	m := model.Mix{Items: []model.MixItem{
		{TemplateID: "A", Weight: 0},
		{TemplateID: "B", Weight: -1},
	}}
	if _, err := SelectTemplate(m, Context{}); err == nil {
		t.Fatal("expected error for non-positive total weight")
	}
}
