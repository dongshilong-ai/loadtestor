package api

import (
	"net/http"
	"testing"

	"example.com/loadtest/internal/store"
)

type planRunViewResp struct {
	store.RunRecord
	PlanName string `json:"plan_name"`
}

func seedTemplate(fs *fakeStore, id string) {
	fs.templates[id] = store.TemplateRecord{ID: id, Name: "t", Protocol: "fix", Body: "35=D"}
}

func TestPlanCRUD(t *testing.T) {
	fs := newFakeStore()
	seedTemplate(fs, tmplID)
	seedTemplate(fs, tmplID2)
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/plans",
		`{"name":"plan","items":[{"template_id":"`+tmplID+`","weight":2},{"template_id":"`+tmplID2+`","weight":1}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}
	created := decode[store.MixRecord](t, rec)
	if !isUUIDv4Shape(created.ID) {
		t.Fatalf("plan id %q is not a UUIDv4", created.ID)
	}
	if created.Name != "plan" || len(created.Items) != 2 {
		t.Fatalf("created = %+v", created)
	}
	if created.RatePerWorker != 500 {
		t.Fatalf("default rate_per_worker = %v, want 500", created.RatePerWorker)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/plans/"+created.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[store.MixRecord](t, rec)
	if got.RatePerWorker != 500 || got.Name != "plan" {
		t.Fatalf("get = %+v", got)
	}

	rec = do(t, h, http.MethodPut, "/api/v1/plans/"+created.ID,
		`{"name":"renamed","rate_per_worker":1000,"items":[{"template_id":"`+tmplID+`","weight":3}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body %s", rec.Code, rec.Body)
	}
	got = decode[store.MixRecord](t, rec)
	if got.Name != "renamed" || got.RatePerWorker != 500 || len(got.Items) != 1 {
		t.Fatalf("updated = %+v", got)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/plans", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body)
	}
	if list := decode[[]store.MixRecord](t, rec); len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list = %+v", list)
	}

	rec = do(t, h, http.MethodDelete, "/api/v1/plans/"+created.ID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/plans/"+created.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestPlanCreateIgnoresRatePerWorker(t *testing.T) {
	fs := newFakeStore()
	seedTemplate(fs, tmplID)
	h := NewRouter(fs)

	for _, body := range []string{
		`{"name":"explicit","rate_per_worker":999,"items":[{"template_id":"` + tmplID + `","weight":1}]}`,
		`{"name":"negative","rate_per_worker":-5,"items":[{"template_id":"` + tmplID + `","weight":1}]}`,
		`{"name":"omitted","items":[{"template_id":"` + tmplID + `","weight":1}]}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/plans", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
		if got := decode[store.MixRecord](t, rec); got.RatePerWorker != 500 {
			t.Fatalf("body %s rate_per_worker = %v, want 500", body, got.RatePerWorker)
		}
	}
}

func TestPlanValidation(t *testing.T) {
	fs := newFakeStore()
	seedTemplate(fs, tmplID)
	h := NewRouter(fs)

	for _, body := range []string{
		`{"items":[{"template_id":"` + tmplID + `","weight":1}]}`,
		`{"name":"p","items":[]}`,
		`{"name":"p","items":[{"template_id":"` + tmplID + `","weight":-1}]}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/plans", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}

	rec := do(t, h, http.MethodPost, "/api/v1/plans",
		`{"name":"p","items":[{"template_id":"`+missingID+`","weight":1}]}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing template status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodPut, "/api/v1/plans/"+missingID,
		`{"name":"p","items":[{"template_id":"`+tmplID+`","weight":1}]}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("update missing status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/plans/"+missingID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get missing status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/plans/"+missingID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestPlanRunsFiltering(t *testing.T) {
	fs := newFakeStore()
	seedTemplate(fs, tmplID)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	plan := decode[store.MixRecord](t, do(t, h, http.MethodPost, "/api/v1/plans",
		`{"name":"plan","items":[{"template_id":"`+tmplID+`","weight":1}]}`))

	// Run that belongs to the plan.
	createRun(t, h, `{"name":"in-plan","mix_id":"`+plan.ID+`","target_rate":10,"duration_sec":10,"worker_count":2,"endpoints":["a:1"],"seed":1}`)
	// Run that does not belong to the plan.
	createRun(t, h, `{"name":"no-plan","target_rate":10,"duration_sec":10,"worker_count":2,"endpoints":["a:1"],"seed":1}`)

	rec := do(t, h, http.MethodGet, "/api/v1/plans/"+plan.ID+"/runs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	runs := decode[[]planRunViewResp](t, rec)
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want 1", runs)
	}
	if runs[0].Name != "in-plan" || runs[0].PlanName != "plan" {
		t.Fatalf("run view = %+v", runs[0])
	}

	if rec := do(t, h, http.MethodGet, "/api/v1/plans/"+missingID+"/runs", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing plan status = %d, body %s", rec.Code, rec.Body)
	}
}
