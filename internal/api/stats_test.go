package api

import (
	"net/http"
	"testing"

	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
)

type runDetailResp struct {
	Run             planRunViewResp                 `json:"run"`
	Shards          []store.ShardRecord             `json:"shards"`
	Stats           *store.ProtocolStats            `json:"stats"`
	StatsByProtocol map[string]*store.ProtocolStats `json:"stats_by_protocol"`
}

type statsResp struct {
	Stats store.ProtocolStats `json:"stats"`
}

func TestCreateRunByTargetMessages(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "fix", Protocol: "fix", Body: "35=D"}
	fs.mixes[mixID] = store.MixRecord{
		ID: mixID, Name: "plan", RatePerWorker: 500,
		Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}},
	}
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h,
		`{"name":"bulk","plan_id":"`+mixID+`","target_messages":100000,"worker_count":4,"endpoints":["a:1"],"seed":1}`)
	if got.Run.TargetMessages != 100000 {
		t.Errorf("target_messages = %d, want 100000", got.Run.TargetMessages)
	}
	if got.Run.TargetRate != 2000 {
		t.Errorf("target_rate = %v, want 2000", got.Run.TargetRate)
	}
	if got.Run.DurationSec != 50 {
		t.Errorf("duration_sec = %d, want 50", got.Run.DurationSec)
	}
	if got.Run.MixID != mixID {
		t.Errorf("mix_id = %q, want %q", got.Run.MixID, mixID)
	}
	if got.Run.State != string(model.StateRunning) {
		t.Errorf("state = %q, want RUNNING", got.Run.State)
	}
	if got.Run.StartedAt == nil {
		t.Error("started_at not set")
	}

	shards := fs.shards[got.Run.ID]
	if len(shards) != 4 {
		t.Fatalf("shards = %d, want 4", len(shards))
	}
	var sum int64
	for _, s := range shards {
		sum += s.Count
	}
	if sum != 100000 {
		t.Errorf("shard counts sum = %d, want 100000", sum)
	}
}

func TestCreateRunByTargetMessagesValidation(t *testing.T) {
	fs := newFakeStore()
	h := NewRouterWithRuns(fs, &fakeRunService{})

	for _, body := range []string{
		// target messages without a plan
		`{"name":"n","target_messages":1000,"worker_count":2,"endpoints":["a:1"]}`,
		// missing plan
		`{"name":"n","plan_id":"` + missingID + `","target_messages":1000,"worker_count":2,"endpoints":["a:1"]}`,
		// worker count
		`{"name":"n","plan_id":"` + mixID + `","target_messages":1000,"worker_count":0,"endpoints":["a:1"]}`,
		// endpoints
		`{"name":"n","plan_id":"` + mixID + `","target_messages":1000,"worker_count":2,"endpoints":[]}`,
		// invalid plan uuid
		`{"name":"n","plan_id":"not-a-uuid","target_messages":1000,"worker_count":2,"endpoints":["a:1"]}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/runs", body)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
	if len(fs.runs) != 0 {
		t.Errorf("persisted %d runs, want 0", len(fs.runs))
	}
}

func TestRunStatsPostAndGet(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "fix", Protocol: "fix", Body: "35=D"}
	fs.mixes[mixID] = store.MixRecord{
		ID: mixID, Name: "PlanX", RatePerWorker: 500,
		Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}},
	}
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())

	rec := do(t, h, http.MethodPost, "/api/v1/runs/"+created.Run.ID+"/stats",
		`{"messages":100,"mean_ms":1.5,"min_ms":1,"max_ms":2,"p50_ms":1.1,"p80_ms":1.2,"p90_ms":1.3,"p99_ms":1.4}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats post status = %d, body %s", rec.Code, rec.Body)
	}
	posted := decode[statsResp](t, rec)
	if posted.Stats.RunID != created.Run.ID {
		t.Errorf("stats run_id = %q, want %q", posted.Stats.RunID, created.Run.ID)
	}
	if posted.Stats.Messages != 100 || posted.Stats.P99MS != 1.4 {
		t.Errorf("stats = %+v", posted.Stats)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body %s", rec.Code, rec.Body)
	}
	detail := decode[runDetailResp](t, rec)
	if detail.Run.PlanName != "PlanX" {
		t.Errorf("plan_name = %q, want PlanX", detail.Run.PlanName)
	}
	if detail.Stats == nil {
		t.Fatal("stats missing from run detail")
	}
	if detail.Stats.Messages != 100 || detail.Stats.P99MS != 1.4 {
		t.Errorf("detail stats = %+v", detail.Stats)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/runs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body)
	}
	list := decode[[]planRunViewResp](t, rec)
	if len(list) != 1 || list[0].PlanName != "PlanX" {
		t.Fatalf("list = %+v", list)
	}

	if rec := do(t, h, http.MethodPost, "/api/v1/runs/"+missingID+"/stats", `{"messages":1}`); rec.Code != http.StatusNotFound {
		t.Fatalf("stats missing run status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestGetRunStatsAbsent(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())

	rec := do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	detail := decode[runDetailResp](t, rec)
	if detail.Stats != nil {
		t.Fatalf("stats = %+v, want null", detail.Stats)
	}
	for _, proto := range []string{"FIX", "BIN"} {
		v, ok := detail.StatsByProtocol[proto]
		if !ok {
			t.Fatalf("stats_by_protocol missing key %q: %+v", proto, detail.StatsByProtocol)
		}
		if v != nil {
			t.Fatalf("stats_by_protocol[%q] = %+v, want null", proto, v)
		}
	}
}

func TestRunProtocolStatsPostAndGet(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "fix", Protocol: "fix", Body: "35=D"}
	fs.mixes[mixID] = store.MixRecord{
		ID: mixID, Name: "PlanX", RatePerWorker: 500,
		Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}},
	}
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())
	id := created.Run.ID

	fixBody := `{"protocol":"FIX","messages":100,"mean_ms":1.5,"min_ms":1,"max_ms":2,` +
		`"p50_ms":1.1,"p80_ms":1.2,"p90_ms":1.3,"p99_ms":1.4}`
	rec := do(t, h, http.MethodPost, "/api/v1/runs/"+id+"/stats", fixBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("FIX stats post status = %d, body %s", rec.Code, rec.Body)
	}
	if posted := decode[statsResp](t, rec); posted.Stats.Protocol != "FIX" || posted.Stats.Messages != 100 {
		t.Fatalf("FIX posted stats = %+v", posted.Stats)
	}

	binBody := `{"protocol":"BIN","messages":200,"mean_ms":2.5,"min_ms":2,"max_ms":3,` +
		`"p50_ms":2.1,"p80_ms":2.2,"p90_ms":2.3,"p99_ms":2.4}`
	rec = do(t, h, http.MethodPost, "/api/v1/runs/"+id+"/stats", binBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("BIN stats post status = %d, body %s", rec.Code, rec.Body)
	}
	if posted := decode[statsResp](t, rec); posted.Stats.Protocol != "BIN" || posted.Stats.Messages != 200 {
		t.Fatalf("BIN posted stats = %+v", posted.Stats)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/runs/"+id, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body %s", rec.Code, rec.Body)
	}
	detail := decode[runDetailResp](t, rec)
	if detail.Run.PlanName != "PlanX" {
		t.Errorf("plan_name = %q, want PlanX", detail.Run.PlanName)
	}

	fix := detail.StatsByProtocol["FIX"]
	if fix == nil {
		t.Fatal("stats_by_protocol.FIX missing")
	}
	if fix.Protocol != "FIX" || fix.Messages != 100 || fix.MeanMS != 1.5 || fix.P99MS != 1.4 {
		t.Errorf("FIX stats = %+v", fix)
	}
	bin := detail.StatsByProtocol["BIN"]
	if bin == nil {
		t.Fatal("stats_by_protocol.BIN missing")
	}
	if bin.Protocol != "BIN" || bin.Messages != 200 || bin.MeanMS != 2.5 || bin.P99MS != 2.4 {
		t.Errorf("BIN stats = %+v", bin)
	}
	if detail.Stats == nil {
		t.Fatal("legacy stats missing")
	}
	if detail.Stats.Protocol != "FIX" || detail.Stats.Messages != 100 {
		t.Errorf("legacy stats = %+v, want FIX", detail.Stats)
	}
}

func TestRunProtocolStatsNormalization(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"lowercase fix", `{"protocol":"fix","messages":1}`, "FIX"},
		{"lme maps to bin", `{"protocol":"lme","messages":1}`, "BIN"},
		{"whitespace and case", `{"protocol":"  LME  ","messages":1}`, "BIN"},
		{"bin", `{"protocol":"bin","messages":1}`, "BIN"},
		{"default fix", `{"messages":1}`, "FIX"},
		{"empty fix", `{"protocol":"","messages":1}`, "FIX"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := newFakeStore()
			seedPlanForRun(fs, 999)
			h := NewRouterWithRuns(fs, &fakeRunService{})
			created := createRun(t, h, validRunBody())
			rec := do(t, h, http.MethodPost, "/api/v1/runs/"+created.Run.ID+"/stats", tc.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
			}
			posted := decode[statsResp](t, rec)
			if posted.Stats.Protocol != tc.want {
				t.Fatalf("protocol = %q, want %q", posted.Stats.Protocol, tc.want)
			}
		})
	}
}

func TestRunProtocolStatsInvalidProtocol(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())
	rec := do(t, h, http.MethodPost, "/api/v1/runs/"+created.Run.ID+"/stats",
		`{"protocol":"xml","messages":1}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestRunProtocolStatsMissingRun(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), &fakeRunService{})
	rec := do(t, h, http.MethodPost, "/api/v1/runs/"+missingID+"/stats",
		`{"protocol":"FIX","messages":1}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestRunStatusTargetMessagesAndPlanName(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "fix", Protocol: "fix", Body: "35=D"}
	fs.mixes[mixID] = store.MixRecord{
		ID: mixID, Name: "PlanX", RatePerWorker: 500,
		Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}},
	}
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h,
		`{"name":"bulk","plan_id":"`+mixID+`","target_messages":1000,"worker_count":2,"endpoints":["a:1"],"seed":1}`)

	rec := do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID+"/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[struct {
		TargetMessages int64  `json:"target_messages"`
		PlanName       string `json:"plan_name"`
	}](t, rec)
	if got.TargetMessages != 1000 {
		t.Errorf("target_messages = %d, want 1000", got.TargetMessages)
	}
	if got.PlanName != "PlanX" {
		t.Errorf("plan_name = %q, want PlanX", got.PlanName)
	}
}
