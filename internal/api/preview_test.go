package api

import (
	"net/http"
	"strings"
	"testing"

	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
)

func TestExtractFIXRefs(t *testing.T) {
	cl, orig := extractFIXRefs("35=D\x0111=ORD7\x0141=ORD3\x0155=ALI")
	if cl != "ORD7" || orig != "ORD3" {
		t.Fatalf("got %q/%q", cl, orig)
	}
	cl, orig = extractFIXRefs("35=D|11=ORD1")
	if cl != "ORD1" || orig != "" {
		t.Fatalf("pipe: got %q/%q", cl, orig)
	}
}

func TestPreviewPlanShape(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{
		ID: tmplID, Name: "Cancel", Protocol: "fix",
		Body: "35=F\x0111={ClOrdID}\x0141={OrigClOrdID}",
	}
	fs.rules[ruleID] = store.RuleRecord{ID: ruleID, TemplateID: tmplID, Field: "ClOrdID", Type: "seq",
		Params: map[string]any{"prefix": "CXL", "start": 1.0, "step": 1.0}}
	fs.rules[ruleID2] = store.RuleRecord{ID: ruleID2, TemplateID: tmplID, Field: "OrigClOrdID", Type: "ref",
		Params: map[string]any{"ref_field": "ClOrdID", "template_id": tmplID2, "mode": "previous", "max_lookback": 100.0,
			"fallback_prefix": "ORD", "fallback_start": 1.0, "fallback_step": 1.0}}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "p", Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}}}

	h := NewRouterWithRuns(fs, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/plans/"+mixID+"/preview", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[previewResponse](t, rec)
	if len(got.Messages) != defaultPreviewCount {
		t.Fatalf("messages = %d, want %d", len(got.Messages), defaultPreviewCount)
	}
	for _, m := range got.Messages {
		if !strings.HasPrefix(m.ClOrdID, "CXL") {
			t.Errorf("clord_id = %q", m.ClOrdID)
		}
		if !strings.HasPrefix(m.OrigClOrdID, "ORD") {
			t.Errorf("orig_clord_id = %q (fallback expected)", m.OrigClOrdID)
		}
		if m.TemplateName != "Cancel" || m.Raw == "" {
			t.Errorf("bad message: %+v", m)
		}
	}
}

func TestPreviewPlanErrors(t *testing.T) {
	fs := newFakeStore()
	h := NewRouterWithRuns(fs, nil)
	if rec := do(t, h, http.MethodPost, "/api/v1/plans/"+missingID+"/preview", `{}`); rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/plans/not-a-uuid/preview", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid status = %d", rec.Code)
	}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "empty", Items: []model.MixItem{}}
	if rec := do(t, h, http.MethodPost, "/api/v1/plans/"+mixID+"/preview", `{}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty status = %d", rec.Code)
	}
}

func TestPreviewPlanCountCap(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "N", Protocol: "fix", Body: "35=D\x0111={ClOrdID}"}
	fs.rules[ruleID] = store.RuleRecord{ID: ruleID, TemplateID: tmplID, Field: "ClOrdID", Type: "seq",
		Params: map[string]any{"prefix": "ORD", "start": 1.0, "step": 1.0}}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "p", Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}}}
	h := NewRouterWithRuns(fs, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/plans/"+mixID+"/preview", `{"count":500}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	got := decode[previewResponse](t, rec)
	if len(got.Messages) != maxPreviewCount {
		t.Fatalf("messages = %d, want cap %d", len(got.Messages), maxPreviewCount)
	}
}

func TestPreviewPlanSkipsMessagesWithoutReference(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{
		ID: tmplID, Name: "Cancel", Protocol: "fix",
		Body: "35=F\x0111={ClOrdID}\x0141={OrigClOrdID}",
	}
	fs.rules[ruleID] = store.RuleRecord{ID: ruleID, TemplateID: tmplID, Field: "ClOrdID", Type: "seq",
		Params: map[string]any{"prefix": "CXL", "start": 1.0, "step": 1.0}}
	fs.rules[ruleID2] = store.RuleRecord{ID: ruleID2, TemplateID: tmplID, Field: "OrigClOrdID", Type: "ref",
		Params: map[string]any{"ref_field": "ClOrdID", "template_id": tmplID2, "mode": "previous", "max_lookback": 100.0}}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "p", Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}}}

	h := NewRouterWithRuns(fs, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/plans/"+mixID+"/preview", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[previewResponse](t, rec)
	if len(got.Messages) != 0 {
		t.Fatalf("messages = %d, want 0 (no referencable messages)", len(got.Messages))
	}
}
