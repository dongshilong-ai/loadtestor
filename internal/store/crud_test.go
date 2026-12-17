package store

import (
	"context"
	"reflect"
	"testing"

	"example.com/loadtest/internal/model"
)

func TestTemplateListUpdateDelete(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	first := TemplateRecord{ID: randomUUID(t), Name: "first", Protocol: "fix", Body: "35=D"}
	second := TemplateRecord{ID: randomUUID(t), Name: "second", Protocol: "lme", Body: "00"}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM templates WHERE id=ANY($1)`,
			[]string{first.ID, second.ID})
	})
	if err := db.CreateTemplate(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateTemplate(ctx, second); err != nil {
		t.Fatal(err)
	}

	list, err := db.ListTemplates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]TemplateRecord{}
	for _, rec := range list {
		byID[rec.ID] = rec
	}
	if !reflect.DeepEqual(byID[first.ID], first) {
		t.Fatalf("list first mismatch: got %+v want %+v", byID[first.ID], first)
	}
	if !reflect.DeepEqual(byID[second.ID], second) {
		t.Fatalf("list second mismatch: got %+v want %+v", byID[second.ID], second)
	}

	first.Name = "renamed"
	if err := db.UpdateTemplate(ctx, first); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetTemplate(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "renamed" {
		t.Fatalf("name after update = %q", got.Name)
	}

	if err := db.DeleteTemplate(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetTemplate(ctx, second.ID); err != ErrNotFound {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestTemplateUpdateDeleteNotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	missing := TemplateRecord{ID: randomUUID(t), Name: "missing", Protocol: "fix", Body: "35=D"}
	if err := db.UpdateTemplate(ctx, missing); err != ErrNotFound {
		t.Fatalf("update: want ErrNotFound, got %v", err)
	}
	if err := db.DeleteTemplate(ctx, missing.ID); err != ErrNotFound {
		t.Fatalf("delete: want ErrNotFound, got %v", err)
	}
}

func TestRuleRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	tmpl := TemplateRecord{ID: randomUUID(t), Name: "n", Protocol: "fix", Body: "35=D"}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM templates WHERE id=$1`, tmpl.ID)
	})
	if err := db.CreateTemplate(ctx, tmpl); err != nil {
		t.Fatal(err)
	}

	rule := RuleRecord{
		ID:         randomUUID(t),
		TemplateID: tmpl.ID,
		Field:      "ClOrdID",
		Type:       "seq",
		Params:     map[string]any{"prefix": "ORD", "start": float64(1), "step": float64(1)},
	}
	if err := db.CreateRule(ctx, rule); err != nil {
		t.Fatal(err)
	}

	rules, err := db.ListRules(ctx, tmpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(rules))
	}
	if !reflect.DeepEqual(rules[0], rule) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", rules[0], rule)
	}

	rule.Field = "OrderID"
	rule.Type = "choice"
	rule.Params = map[string]any{"values": []any{"A", "B"}}
	if err := db.UpdateRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	rules, err = db.ListRules(ctx, tmpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rules[0], rule) {
		t.Fatalf("update mismatch:\n got %+v\nwant %+v", rules[0], rule)
	}

	if err := db.DeleteRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	rules, err = db.ListRules(ctx, tmpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rules == nil {
		t.Fatal("ListRules returned nil slice, want empty slice")
	}
	if len(rules) != 0 {
		t.Fatalf("got %d rules after delete, want 0", len(rules))
	}
}

func TestRuleUpdateDeleteNotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	missing := RuleRecord{ID: randomUUID(t), TemplateID: randomUUID(t), Field: "F", Type: "seq", Params: map[string]any{}}
	if err := db.UpdateRule(ctx, missing); err != ErrNotFound {
		t.Fatalf("update: want ErrNotFound, got %v", err)
	}
	if err := db.DeleteRule(ctx, missing.ID); err != ErrNotFound {
		t.Fatalf("delete: want ErrNotFound, got %v", err)
	}
}

func TestMixRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	mix := MixRecord{
		ID:   randomUUID(t),
		Name: "mix",
		Items: []model.MixItem{
			{TemplateID: randomUUID(t), Weight: 3},
			{TemplateID: randomUUID(t), Weight: 1},
		},
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM mixes WHERE id=$1`, mix.ID)
	})
	if err := db.CreateMix(ctx, mix); err != nil {
		t.Fatal(err)
	}

	got, err := db.GetMix(ctx, mix.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, mix) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, mix)
	}

	list, err := db.ListMixes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rec := range list {
		if rec.ID == mix.ID {
			found = true
			if !reflect.DeepEqual(rec, mix) {
				t.Fatalf("list mismatch: got %+v want %+v", rec, mix)
			}
		}
	}
	if !found {
		t.Fatal("created mix missing from list")
	}

	mix.Name = "renamed"
	mix.Items = []model.MixItem{{TemplateID: randomUUID(t), Weight: 2}}
	if err := db.UpdateMix(ctx, mix); err != nil {
		t.Fatal(err)
	}
	got, err = db.GetMix(ctx, mix.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, mix) {
		t.Fatalf("update mismatch:\n got %+v\nwant %+v", got, mix)
	}

	if err := db.DeleteMix(ctx, mix.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetMix(ctx, mix.ID); err != ErrNotFound {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestMixUpdateDeleteNotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	missing := MixRecord{ID: randomUUID(t), Name: "missing", Items: []model.MixItem{}}
	if err := db.UpdateMix(ctx, missing); err != ErrNotFound {
		t.Fatalf("update: want ErrNotFound, got %v", err)
	}
	if err := db.DeleteMix(ctx, missing.ID); err != ErrNotFound {
		t.Fatalf("delete: want ErrNotFound, got %v", err)
	}
}

func TestGetInstrumentCatalog(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	symbol := "TEST" + randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM instruments WHERE symbol=$1`, symbol)
	})
	if _, err := db.Pool.Exec(ctx,
		`INSERT INTO instruments(symbol,catalog) VALUES($1,'{"ticker":"AAPL","lot":100}'::jsonb)`,
		symbol); err != nil {
		t.Fatal(err)
	}
	catalog, err := db.GetInstrumentCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := catalog[symbol]
	if !ok {
		t.Fatalf("symbol %q missing from catalog", symbol)
	}
	if got["ticker"] != "AAPL" {
		t.Fatalf("ticker = %v", got["ticker"])
	}
	if got["lot"] != float64(100) {
		t.Fatalf("lot = %v", got["lot"])
	}
}

func TestListInstruments(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	symbol := "TEST" + randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM instruments WHERE symbol=$1`, symbol)
	})
	if _, err := db.Pool.Exec(ctx,
		`INSERT INTO instruments(symbol,catalog) VALUES($1,'{}'::jsonb)`, symbol); err != nil {
		t.Fatal(err)
	}
	symbols, err := db.ListInstruments(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if symbols == nil {
		t.Fatal("ListInstruments returned nil slice, want empty slice")
	}
	found := false
	for _, s := range symbols {
		if s == symbol {
			found = true
		}
	}
	if !found {
		t.Fatalf("instrument %q missing from %v", symbol, symbols)
	}
}
