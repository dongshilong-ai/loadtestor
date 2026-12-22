package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
)

func (f *fakeStore) CreateRun(_ context.Context, r store.RunRecord) error {
	f.runs[r.ID] = r
	return nil
}

func (f *fakeStore) GetRun(_ context.Context, id string) (store.RunRecord, error) {
	r, ok := f.runs[id]
	if !ok {
		return store.RunRecord{}, store.ErrNotFound
	}
	return r, nil
}

func (f *fakeStore) UpdateRunState(_ context.Context, id, state string) error {
	r, ok := f.runs[id]
	if !ok {
		return store.ErrNotFound
	}
	now := time.Now().UTC()
	r.State = state
	if state == string(model.StateRunning) && r.StartedAt == nil {
		r.StartedAt = &now
	}
	switch model.RunState(state) {
	case model.StateCompleted, model.StateFailed, model.StateStopped:
		if r.FinishedAt == nil {
			r.FinishedAt = &now
		}
	}
	f.runs[id] = r
	return nil
}

func (f *fakeStore) UpsertRunStats(_ context.Context, s store.RunStats) error {
	f.stats[s.RunID] = s
	return nil
}

func (f *fakeStore) GetRunStats(_ context.Context, runID string) (store.RunStats, error) {
	s, ok := f.stats[runID]
	if !ok {
		return store.RunStats{}, store.ErrNotFound
	}
	return s, nil
}

func (f *fakeStore) UpsertProtocolStats(_ context.Context, s store.ProtocolStats) error {
	byProto, ok := f.protoStats[s.RunID]
	if !ok {
		byProto = map[string]store.ProtocolStats{}
		f.protoStats[s.RunID] = byProto
	}
	byProto[s.Protocol] = s
	return nil
}

func (f *fakeStore) ListProtocolStats(_ context.Context, runID string) ([]store.ProtocolStats, error) {
	out := []store.ProtocolStats{}
	for _, s := range f.protoStats[runID] {
		out = append(out, s)
	}
	return out, nil
}

func (f *fakeStore) InsertShards(_ context.Context, shards []store.ShardRecord) error {
	for _, s := range shards {
		f.shards[s.RunID] = append(f.shards[s.RunID], s)
	}
	return nil
}

func (f *fakeStore) ListShards(_ context.Context, runID string) ([]store.ShardRecord, error) {
	out := make([]store.ShardRecord, 0, len(f.shards[runID]))
	out = append(out, f.shards[runID]...)
	return out, nil
}

func (f *fakeStore) ListRuns(context.Context) ([]store.RunRecord, error) {
	out := make([]store.RunRecord, 0, len(f.runs))
	for _, r := range f.runs {
		out = append(out, r)
	}
	return out, nil
}

func (f *fakeStore) CreateSlices(_ context.Context, slices []store.SliceRecord) error {
	f.sliceMu.Lock()
	defer f.sliceMu.Unlock()
	for _, s := range slices {
		f.sliceSeq++
		s.ID = f.sliceSeq
		if s.Status == "" {
			s.Status = "PENDING"
		}
		f.slices[s.RunID] = append(f.slices[s.RunID], s)
	}
	return nil
}

func (f *fakeStore) ClaimSlice(_ context.Context, runID, workerID string) (store.SliceRecord, bool, error) {
	f.sliceMu.Lock()
	defer f.sliceMu.Unlock()
	list := f.slices[runID]
	for i := range list {
		if list[i].Status == "PENDING" {
			now := time.Now().UTC()
			list[i].Status = "CLAIMED"
			list[i].ClaimedBy = workerID
			list[i].ClaimedAt = &now
			list[i].Attempts++
			f.slices[runID] = list
			return list[i], true, nil
		}
	}
	return store.SliceRecord{}, false, nil
}

func (f *fakeStore) CompleteSlice(_ context.Context, runID string, sliceID int64, status string) error {
	if status != "DONE" && status != "FAILED" {
		return errors.New("invalid slice status")
	}
	f.sliceMu.Lock()
	defer f.sliceMu.Unlock()
	list := f.slices[runID]
	for i := range list {
		if list[i].ID == sliceID {
			now := time.Now().UTC()
			list[i].Status = status
			list[i].CompletedAt = &now
			f.slices[runID] = list
			return nil
		}
	}
	return store.ErrNotFound
}

func (f *fakeStore) SliceStatus(_ context.Context, runID string) (store.SliceStatus, error) {
	f.sliceMu.Lock()
	defer f.sliceMu.Unlock()
	var status store.SliceStatus
	for _, s := range f.slices[runID] {
		status.Total++
		switch s.Status {
		case "PENDING":
			status.Pending++
		case "CLAIMED":
			status.Claimed++
		case "DONE":
			status.Done++
		case "FAILED":
			status.Failed++
		}
	}
	status.Processed = status.Done + status.Failed
	if status.Total > 0 {
		status.Percent = 100 * float64(status.Processed) / float64(status.Total)
	}
	return status, nil
}

type fakeRunService struct {
	started  []model.Run
	stopped  []model.Run
	job      string
	startErr error
	stopErr  error
}

func (f *fakeRunService) Start(_ context.Context, run model.Run) (string, error) {
	f.started = append(f.started, run)
	if f.startErr != nil {
		return "", f.startErr
	}
	if f.job != "" {
		return f.job, nil
	}
	return "job-1", nil
}

func (f *fakeRunService) Stop(_ context.Context, run model.Run) error {
	f.stopped = append(f.stopped, run)
	return f.stopErr
}

const (
	runID = "55555555-5555-4555-8555-555555555555"
)

type planShardResp struct {
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	Seed       int64   `json:"seed"`
}

type protocolEstimateResp struct {
	Protocol        string  `json:"protocol"`
	Messages        int64   `json:"messages"`
	AvgMessageBytes float64 `json:"avg_message_bytes"`
	EstPayloadBytes int64   `json:"est_payload_bytes"`
	EstPcapBytes    int64   `json:"est_pcap_bytes"`
}

type planResp struct {
	Total           int64                           `json:"total"`
	WorkerCount     int                             `json:"worker_count"`
	Shards          []planShardResp                 `json:"shards"`
	AvgMessageBytes float64                         `json:"avg_message_bytes"`
	EstPayloadBytes int64                           `json:"est_payload_bytes"`
	EstPcapBytes    int64                           `json:"est_pcap_bytes"`
	ByProtocol      map[string]protocolEstimateResp `json:"by_protocol"`
}

type createRunResp struct {
	Run store.RunRecord `json:"run"`
	Job string          `json:"job"`
}

type getRunResp struct {
	Run    store.RunRecord     `json:"run"`
	Shards []store.ShardRecord `json:"shards"`
}

type statusShardResp struct {
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	State      string  `json:"state"`
	Protocol   string  `json:"protocol"`
}

type statusResp struct {
	ID            string            `json:"id"`
	State         string            `json:"state"`
	TotalMessages int64             `json:"total_messages"`
	Shards        []statusShardResp `json:"shards"`
}

func validRunBody() string {
	return `{"name":"smoke","mix_id":"` + mixID + `","target_rate":10,"duration_sec":10,` +
		`"worker_count":2,"endpoints":["a:1","b:2"],"seed":7}`
}

func createRun(t *testing.T, h http.Handler, body string) createRunResp {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/v1/runs", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}
	return decode[createRunResp](t, rec)
}

func TestPlanRun(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_rate":10,"duration_sec":10,"worker_count":3,"seed":42}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	if got.Total != 100 {
		t.Errorf("total = %d, want 100", got.Total)
	}
	if got.WorkerCount != len(got.Shards) || got.WorkerCount != 3 {
		t.Errorf("worker_count = %d, shards = %d, want 3/3", got.WorkerCount, len(got.Shards))
	}
	var sum int64
	var start int64
	for i, s := range got.Shards {
		if s.ID != i {
			t.Errorf("shard %d id = %d", i, s.ID)
		}
		if s.StartIndex != start {
			t.Errorf("shard %d start = %d, want %d", i, s.StartIndex, start)
		}
		if i == 0 && s.Seed != 42 {
			t.Errorf("first seed = %d, want 42", s.Seed)
		}
		sum += s.Count
		start += s.Count
	}
	if sum != 100 || start != 100 {
		t.Errorf("counts sum = %d, end = %d, want 100", sum, start)
	}
}

func TestPlanRunInvalid(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)
	for _, body := range []string{
		`{"duration_sec":10,"worker_count":2}`,
		`{"target_rate":0,"duration_sec":10,"worker_count":2}`,
		`{"target_rate":10,"duration_sec":0,"worker_count":2}`,
		`{"target_rate":10,"duration_sec":10,"worker_count":0}`,
		`{"target_rate":`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/runs/plan", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
}

func TestPlanRunZeroTotal(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)
	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_rate":0.5,"duration_sec":1,"worker_count":1}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestCreateRunWithService(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	svc := &fakeRunService{job: "run-job-1"}
	h := NewRouterWithRuns(fs, svc)

	got := createRun(t, h, validRunBody())
	if !isUUIDv4Shape(got.Run.ID) {
		t.Fatalf("run id %q is not a UUIDv4", got.Run.ID)
	}
	if got.Run.State != string(model.StateRunning) {
		t.Errorf("state = %q, want RUNNING", got.Run.State)
	}
	if got.Run.MixID != mixID {
		t.Errorf("mix_id = %q", got.Run.MixID)
	}
	if got.Job != "run-job-1" {
		t.Errorf("job = %q", got.Job)
	}
	if len(svc.started) != 1 {
		t.Fatalf("Start called %d times, want 1", len(svc.started))
	}
	if svc.started[0].ID != got.Run.ID {
		t.Errorf("Start run id = %q, want %q", svc.started[0].ID, got.Run.ID)
	}
	if svc.started[0].State != model.StatePending {
		t.Errorf("Start state = %q, want PENDING", svc.started[0].State)
	}

	stored, ok := fs.runs[got.Run.ID]
	if !ok {
		t.Fatalf("run %q not persisted", got.Run.ID)
	}
	if stored.State != string(model.StateRunning) {
		t.Errorf("stored state = %q, want RUNNING", stored.State)
	}
	shards := fs.shards[got.Run.ID]
	if len(shards) != 2 {
		t.Fatalf("stored %d shards, want 2", len(shards))
	}
	var sum int64
	for _, s := range shards {
		if s.State != string(model.StatePending) {
			t.Errorf("shard %d state = %q, want PENDING", s.ShardID, s.State)
		}
		sum += s.Count
	}
	if sum != 100 {
		t.Errorf("shard counts sum = %d, want 100", sum)
	}
}

func seedPlanForRun(fs *fakeStore, planRate float64) {
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "fix", Protocol: "fix", Body: "35=D"}
	fs.mixes[mixID] = store.MixRecord{
		ID:            mixID,
		Name:          "plan",
		Items:         []model.MixItem{{TemplateID: tmplID, Weight: 1}},
		RatePerWorker: planRate,
	}
}

func seedBinPlanForRun(fs *fakeStore) {
	fs.templates[tmplID2] = store.TemplateRecord{ID: tmplID2, Name: "bin", Protocol: "lme", Body: "00"}
	fs.mixes[mixID] = store.MixRecord{
		ID:    mixID,
		Name:  "binary",
		Items: []model.MixItem{{TemplateID: tmplID2, Weight: 1}},
	}
}

func seedMixedPlanForRun(fs *fakeStore) {
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "fix", Protocol: "fix", Body: "35=D"}
	fs.templates[tmplID2] = store.TemplateRecord{ID: tmplID2, Name: "bin", Protocol: "lme", Body: "00"}
	fs.mixes[mixID] = store.MixRecord{
		ID:   mixID,
		Name: "mixed",
		Items: []model.MixItem{
			{TemplateID: tmplID, Weight: 3},
			{TemplateID: tmplID2, Weight: 1},
		},
	}
}

func TestCreateRunTargetMessagesUsesRequestRatePerWorker(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999) // plan rate must be ignored
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"bulk","plan_id":"`+mixID+`","target_messages":100000,`+
		`"worker_count":4,"rate_per_worker":250,"endpoints":["a:1"],"seed":1}`)
	if got.Run.TargetRate != 1000 {
		t.Errorf("target_rate = %v, want 1000", got.Run.TargetRate)
	}
	if got.Run.DurationSec != 100 {
		t.Errorf("duration_sec = %d, want 100", got.Run.DurationSec)
	}
	if got.Run.RatePerWorker != 250 {
		t.Errorf("rate_per_worker = %v, want 250", got.Run.RatePerWorker)
	}
	if got.Run.TargetMessages != 100000 {
		t.Errorf("target_messages = %d, want 100000", got.Run.TargetMessages)
	}
	var sum int64
	for _, s := range fs.shards[got.Run.ID] {
		sum += s.Count
	}
	if sum != 100000 {
		t.Errorf("shard counts sum = %d, want 100000", sum)
	}
}

func TestCreateRunTargetMessagesDefaultsRatePerWorker(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999) // plan rate must be ignored
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"bulk","plan_id":"`+mixID+`","target_messages":100000,`+
		`"worker_count":4,"endpoints":["a:1"],"seed":1}`)
	if got.Run.RatePerWorker != 500 {
		t.Errorf("rate_per_worker = %v, want 500", got.Run.RatePerWorker)
	}
	if got.Run.TargetRate != 2000 {
		t.Errorf("target_rate = %v, want 2000", got.Run.TargetRate)
	}
	if got.Run.DurationSec != 50 {
		t.Errorf("duration_sec = %d, want 50", got.Run.DurationSec)
	}
}

func TestRunViewsIncludeRatePerWorker(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, `{"name":"bulk","plan_id":"`+mixID+`","target_messages":10000,`+
		`"worker_count":2,"rate_per_worker":250,"endpoints":["a:1"],"seed":1}`)

	listRec := do(t, h, http.MethodGet, "/api/v1/runs", "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", listRec.Code, listRec.Body)
	}
	list := decode[[]store.RunRecord](t, listRec)
	found := false
	for _, r := range list {
		if r.ID == created.Run.ID {
			found = true
			if r.RatePerWorker != 250 {
				t.Errorf("list rate_per_worker = %v, want 250", r.RatePerWorker)
			}
		}
	}
	if !found {
		t.Fatalf("created run %q missing from list", created.Run.ID)
	}

	getRec := do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID, "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body %s", getRec.Code, getRec.Body)
	}
	got := decode[getRunResp](t, getRec)
	if got.Run.RatePerWorker != 250 {
		t.Errorf("get rate_per_worker = %v, want 250", got.Run.RatePerWorker)
	}
}

func TestCreateRunValidation(t *testing.T) {
	fs := newFakeStore()
	svc := &fakeRunService{}
	h := NewRouterWithRuns(fs, svc)
	for _, body := range []string{
		`{"target_rate":10,"duration_sec":10,"worker_count":2,"endpoints":["a:1"]}`,
		`{"name":"n","duration_sec":10,"worker_count":2,"endpoints":["a:1"]}`,
		`{"name":"n","target_rate":10,"worker_count":2,"endpoints":["a:1"]}`,
		`{"name":"n","target_rate":10,"duration_sec":10,"endpoints":["a:1"]}`,
		`{"name":"n","target_rate":10,"duration_sec":10,"worker_count":2,"endpoints":[]}`,
		`{"name":"n","target_rate":10,"duration_sec":10,"worker_count":2,"endpoints":["a:1"],"mix_id":"not-a-uuid"}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/runs", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
	if len(svc.started) != 0 {
		t.Errorf("Start called %d times, want 0", len(svc.started))
	}
	if len(fs.runs) != 0 {
		t.Errorf("persisted %d runs, want 0", len(fs.runs))
	}
}

func TestCreateRunWithoutService(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/runs", validRunBody())
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[struct {
		Run store.RunRecord `json:"run"`
		Job *string         `json:"job"`
	}](t, rec)
	if got.Run.State != string(model.StatePending) {
		t.Errorf("state = %q, want PENDING", got.Run.State)
	}
	if got.Job != nil {
		t.Errorf("job = %q, want absent", *got.Job)
	}
	if fs.runs[got.Run.ID].State != string(model.StatePending) {
		t.Errorf("stored state = %q, want PENDING", fs.runs[got.Run.ID].State)
	}
}

func TestCreateRunStartFailure(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	svc := &fakeRunService{startErr: errors.New("create boom")}
	h := NewRouterWithRuns(fs, svc)

	rec := do(t, h, http.MethodPost, "/api/v1/runs", validRunBody())
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if len(svc.started) != 1 {
		t.Fatalf("Start called %d times, want 1", len(svc.started))
	}
	if len(fs.runs) != 1 {
		t.Fatalf("persisted %d runs, want 1", len(fs.runs))
	}
	for _, r := range fs.runs {
		if r.State != string(model.StateFailed) {
			t.Errorf("state = %q, want FAILED", r.State)
		}
	}
}

func TestListRuns(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())

	rec := do(t, h, http.MethodGet, "/api/v1/runs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	list := decode[[]store.RunRecord](t, rec)
	if len(list) != 1 || list[0].ID != created.Run.ID {
		t.Fatalf("list = %+v", list)
	}
}

func TestGetRun(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())

	rec := do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[getRunResp](t, rec)
	if got.Run.ID != created.Run.ID {
		t.Errorf("run id = %q", got.Run.ID)
	}
	if len(got.Shards) != 2 {
		t.Fatalf("shards = %d, want 2", len(got.Shards))
	}
}

func TestGetRunErrors(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)
	if rec := do(t, h, http.MethodGet, "/api/v1/runs/"+missingID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodGet, "/api/v1/runs/not-a-uuid", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestRunStatus(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})
	created := createRun(t, h, validRunBody())

	rec := do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID+"/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[statusResp](t, rec)
	if got.ID != created.Run.ID {
		t.Errorf("id = %q", got.ID)
	}
	if got.State != string(model.StateRunning) {
		t.Errorf("state = %q, want RUNNING", got.State)
	}
	if got.TotalMessages != 100 {
		t.Errorf("total_messages = %d, want 100", got.TotalMessages)
	}
	if len(got.Shards) != 2 {
		t.Fatalf("shards = %d, want 2", len(got.Shards))
	}
	var sum int64
	for _, s := range got.Shards {
		if s.State != string(model.StatePending) {
			t.Errorf("shard %d state = %q, want PENDING", s.ID, s.State)
		}
		sum += s.Count
	}
	if sum != 100 {
		t.Errorf("shard counts sum = %d, want 100", sum)
	}
}

func TestStopRun(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	svc := &fakeRunService{}
	h := NewRouterWithRuns(fs, svc)
	created := createRun(t, h, validRunBody())

	rec := do(t, h, http.MethodPost, "/api/v1/runs/"+created.Run.ID+"/stop", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[struct {
		Run store.RunRecord `json:"run"`
	}](t, rec)
	if got.Run.State != string(model.StateStopped) {
		t.Errorf("state = %q, want STOPPED", got.Run.State)
	}
	if len(svc.stopped) != 1 {
		t.Fatalf("Stop called %d times, want 1", len(svc.stopped))
	}
	if svc.stopped[0].ID != created.Run.ID {
		t.Errorf("Stop run id = %q", svc.stopped[0].ID)
	}
	if fs.runs[created.Run.ID].State != string(model.StateStopped) {
		t.Errorf("stored state = %q, want STOPPED", fs.runs[created.Run.ID].State)
	}
}

func TestStopRunErrors(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), &fakeRunService{})
	if rec := do(t, h, http.MethodPost, "/api/v1/runs/"+missingID+"/stop", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/runs/not-a-uuid/stop", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestCreateRunZeroTotal(t *testing.T) {
	fs := newFakeStore()
	svc := &fakeRunService{}
	h := NewRouterWithRuns(fs, svc)

	rec := do(t, h, http.MethodPost, "/api/v1/runs",
		`{"name":"tiny","target_rate":0.5,"duration_sec":1,"worker_count":1,"endpoints":["a:1"]}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if len(fs.runs) != 0 {
		t.Errorf("persisted %d runs, want 0", len(fs.runs))
	}
	if len(svc.started) != 0 {
		t.Errorf("Start called %d times, want 0", len(svc.started))
	}
}

func TestStopTerminalRunConflict(t *testing.T) {
	fs := newFakeStore()
	fs.runs[runID] = store.RunRecord{ID: runID, Name: "done", State: string(model.StateCompleted)}
	svc := &fakeRunService{}
	h := NewRouterWithRuns(fs, svc)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/"+runID+"/stop", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if body := decode[errorBody](t, rec); body.Error == "" {
		t.Error("conflict response missing error message")
	}
	if len(svc.stopped) != 0 {
		t.Errorf("Stop called %d times, want 0", len(svc.stopped))
	}
	if got := fs.runs[runID].State; got != string(model.StateCompleted) {
		t.Errorf("state = %q, want COMPLETED", got)
	}
}

func TestPlanRunTrafficEstimate(t *testing.T) {
	fs := newFakeStore()
	body := "35=D\x0111={ClOrdID}\x0155={Symbol}\x0138={Qty}"
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "new", Protocol: "fix", Body: body}
	fs.rules[ruleID] = store.RuleRecord{ID: ruleID, TemplateID: tmplID, Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "ORD", "start": 1.0, "step": 1.0}}
	fs.rules[ruleID2] = store.RuleRecord{ID: ruleID2, TemplateID: tmplID, Field: "Symbol", Type: "choice", Params: map[string]any{"values": []any{"ALI", "CUP"}}}
	qtyRule := "22222222-4444-4444-8444-444444444444"
	fs.rules[qtyRule] = store.RuleRecord{ID: qtyRule, TemplateID: tmplID, Field: "Qty", Type: "int_range", Params: map[string]any{"min": 1.0, "max": 10.0}}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "mix", Items: []model.MixItem{{TemplateID: tmplID, Weight: 1}}}

	h := NewRouterWithRuns(fs, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_rate":100,"duration_sec":10,"worker_count":2,"seed":1,"mix_id":"`+mixID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	if got.Total != 1000 {
		t.Fatalf("total = %d, want 1000", got.Total)
	}
	if got.AvgMessageBytes <= 0 {
		t.Fatalf("avg_message_bytes = %v, want > 0", got.AvgMessageBytes)
	}
	if got.EstPayloadBytes != int64(got.AvgMessageBytes*float64(got.Total)) {
		t.Errorf("est_payload_bytes = %d, inconsistent with avg*total", got.EstPayloadBytes)
	}
	if got.EstPcapBytes <= got.EstPayloadBytes {
		t.Errorf("est_pcap_bytes = %d should exceed payload %d", got.EstPcapBytes, got.EstPayloadBytes)
	}
}

// seedSelectingOrderThenCancel finds a seed whose first index selects tmplID and
// which selects tmplID2 somewhere in the first 100 sampled indices. This keeps
// the "nearest prior order" reference resolvable for every sampled index.
func seedSelectingOrderThenCancel(t *testing.T, mix model.Mix) int64 {
	t.Helper()
	for seed := int64(1); seed < 100000; seed++ {
		tid, err := generate.SelectTemplate(mix, generate.Context{Seed: seed, Shard: 0, Index: 0})
		if err != nil {
			t.Fatal(err)
		}
		if tid != tmplID {
			continue
		}
		for i := int64(1); i < 100; i++ {
			ctid, err := generate.SelectTemplate(mix, generate.Context{Seed: seed, Shard: 0, Index: i})
			if err != nil {
				t.Fatal(err)
			}
			if ctid == tmplID2 {
				return seed
			}
		}
	}
	t.Fatal("no seed selects an order at index 0 and a cancel in the sample window")
	return 0
}

func TestPlanRunTrafficEstimateWithOrderReference(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "new", Protocol: "fix", Body: "35=D\x0111={ClOrdID}\x01"}
	fs.templates[tmplID2] = store.TemplateRecord{ID: tmplID2, Name: "cancel", Protocol: "fix", Body: "35=F\x0111={ClOrdID}\x0141={OrigClOrdID}\x01"}
	fs.rules[ruleID] = store.RuleRecord{ID: ruleID, TemplateID: tmplID, Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "ORD", "start": 1.0, "step": 1.0}}
	fs.rules[ruleID2] = store.RuleRecord{ID: ruleID2, TemplateID: tmplID2, Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "CXL", "start": 1.0, "step": 1.0}}
	cancelRefRuleID := "22222222-5555-4555-8555-555555555555"
	fs.rules[cancelRefRuleID] = store.RuleRecord{
		ID: cancelRefRuleID, TemplateID: tmplID2, Field: "OrigClOrdID", Type: "ref",
		Params: map[string]any{"ref_field": "ClOrdID", "template_id": tmplID, "mode": "previous"},
	}
	mix := model.Mix{Items: []model.MixItem{
		{TemplateID: tmplID, Weight: 1},
		{TemplateID: tmplID2, Weight: 1},
	}}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "mix", Items: mix.Items}

	seed := seedSelectingOrderThenCancel(t, mix)
	h := NewRouterWithRuns(fs, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		fmt.Sprintf(`{"target_rate":100,"duration_sec":10,"worker_count":2,"seed":%d,"mix_id":"%s"}`, seed, mixID))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	if got.AvgMessageBytes <= 0 {
		t.Fatalf("avg_message_bytes = %v, want > 0", got.AvgMessageBytes)
	}
}

func TestPlanRunTrafficEstimateErrors(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)
	base := `{"target_rate":10,"duration_sec":10,"worker_count":2,"seed":1,"mix_id":`
	if rec := do(t, h, http.MethodPost, "/api/v1/runs/plan", base+`"not-a-uuid"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid mix status = %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/runs/plan", base+`"`+missingID+`"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("missing mix status = %d, body %s", rec.Code, rec.Body)
	}
}

// seedMixedProtocolMix registers a FIX template (weight 3) and an LME template
// (weight 1) and a mix referencing both.
func seedMixedProtocolMix(t *testing.T, fs *fakeStore) {
	t.Helper()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "order", Protocol: "fix", Body: "35=D\x0111=ABC\x0155=ALI\x01"}
	fs.templates[tmplID2] = store.TemplateRecord{ID: tmplID2, Name: "market", Protocol: "lme", Body: "0A1B2C3D4E5F6071"}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "mixed", Items: []model.MixItem{
		{TemplateID: tmplID, Weight: 3},
		{TemplateID: tmplID2, Weight: 1},
	}}
}

func TestPlanRunPerProtocolEstimate(t *testing.T) {
	fs := newFakeStore()
	seedMixedProtocolMix(t, fs)
	h := NewRouterWithRuns(fs, nil)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_messages":400,"worker_count":2,"seed":1,"mix_id":"`+mixID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	if got.Total != 400 {
		t.Fatalf("total = %d, want 400", got.Total)
	}
	fix, ok := got.ByProtocol["FIX"]
	if !ok {
		t.Fatal("by_protocol missing FIX")
	}
	bin, ok := got.ByProtocol["BIN"]
	if !ok {
		t.Fatal("by_protocol missing BIN")
	}
	if fix.Messages != 300 {
		t.Errorf("FIX.messages = %d, want 300", fix.Messages)
	}
	if bin.Messages != 100 {
		t.Errorf("BIN.messages = %d, want 100", bin.Messages)
	}
	if fix.EstPayloadBytes <= 0 || bin.EstPayloadBytes <= 0 {
		t.Errorf("payloads must be positive: fix=%d bin=%d", fix.EstPayloadBytes, bin.EstPayloadBytes)
	}
	if fix.EstPayloadBytes+bin.EstPayloadBytes != got.EstPayloadBytes {
		t.Errorf("overall payload %d != sum %d", got.EstPayloadBytes, fix.EstPayloadBytes+bin.EstPayloadBytes)
	}
	if fix.EstPcapBytes+bin.EstPcapBytes != got.EstPcapBytes {
		t.Errorf("overall pcap %d != sum %d", got.EstPcapBytes, fix.EstPcapBytes+bin.EstPcapBytes)
	}
	if got.AvgMessageBytes <= 0 {
		t.Errorf("avg_message_bytes = %v, want > 0", got.AvgMessageBytes)
	}
}

func TestPlanRunPerProtocolFilterFix(t *testing.T) {
	fs := newFakeStore()
	seedMixedProtocolMix(t, fs)
	h := NewRouterWithRuns(fs, nil)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_messages":400,"worker_count":2,"seed":1,"mix_id":"`+mixID+`","protocol":"fix"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	fix := got.ByProtocol["FIX"]
	bin := got.ByProtocol["BIN"]
	if fix.Messages != 400 {
		t.Errorf("FIX.messages = %d, want 400", fix.Messages)
	}
	if bin.Messages != 0 || bin.EstPayloadBytes != 0 || bin.EstPcapBytes != 0 {
		t.Errorf("BIN should be zero, got %+v", bin)
	}
}

func TestPlanRunPerProtocolFilterAbsent(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "order", Protocol: "fix", Body: "35=D\x01"}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "fix-only", Items: []model.MixItem{
		{TemplateID: tmplID, Weight: 1},
	}}
	h := NewRouterWithRuns(fs, nil)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_messages":400,"worker_count":2,"seed":1,"mix_id":"`+mixID+`","protocol":"bin"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422, body %s", rec.Code, rec.Body)
	}
}

func TestPlanRunEstimateJSONBinaryFrameSize(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID2] = store.TemplateRecord{ID: tmplID2, Name: "logout", Protocol: "lme", Body: `{"MsgType":6,"SessionStatus":4}`}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "bin", Items: []model.MixItem{{TemplateID: tmplID2, Weight: 1}}}
	h := NewRouterWithRuns(fs, nil)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_messages":10,"worker_count":1,"seed":1,"mix_id":"`+mixID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	bin, ok := got.ByProtocol["BIN"]
	if !ok {
		t.Fatal("by_protocol missing BIN")
	}
	// A Logout with SessionStatus has 53 header + 1 body + 4 checksum bytes.
	if bin.AvgMessageBytes != 58 {
		t.Fatalf("BIN avg_message_bytes = %v, want 58", bin.AvgMessageBytes)
	}
}

func TestPlanRunPerProtocolNoMix(t *testing.T) {
	h := NewRouterWithRuns(newFakeStore(), nil)

	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_messages":400,"worker_count":2,"seed":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	if got.Total != 400 {
		t.Fatalf("total = %d, want 400", got.Total)
	}
	for _, key := range []string{"FIX", "BIN"} {
		p, ok := got.ByProtocol[key]
		if !ok {
			t.Fatalf("by_protocol missing %s", key)
		}
		if p.Protocol != key {
			t.Errorf("%s.protocol = %q", key, p.Protocol)
		}
		if p.Messages != 0 || p.AvgMessageBytes != 0 || p.EstPayloadBytes != 0 || p.EstPcapBytes != 0 {
			t.Errorf("%s should be zero, got %+v", key, p)
		}
	}
}

func TestPlanRunSkipsSamplesWithoutReference(t *testing.T) {
	fs := newFakeStore()
	const amendBody = `{"MsgType":13,"ClientOrderID":"{ClOrdID}","OriginalClientOrderID":"{OrigClOrdID}","SecurityID":{SecurityID},"Side":{Side}}`
	fs.templates[tmplID2] = store.TemplateRecord{ID: tmplID2, Name: "amend-only", Protocol: "lme", Body: amendBody}
	fs.rules["r1"] = store.RuleRecord{ID: "r1", TemplateID: tmplID2, Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "AMD", "start": 1.0, "step": 1.0}}
	fs.rules["r2"] = store.RuleRecord{ID: "r2", TemplateID: tmplID2, Field: "OrigClOrdID", Type: "ref", Params: map[string]any{
		"ref_field": "ClOrdID", "template_id": "11111111-1111-4111-8111-000000000004",
		"mode": "previous", "max_lookback": 1000.0,
		"fallback_prefix": "FB", "fallback_start": 1.0, "fallback_step": 1.0,
	}}
	fs.rules["r3"] = store.RuleRecord{ID: "r3", TemplateID: tmplID2, Field: "SecurityID", Type: "choice", Params: map[string]any{"values": []any{"1001"}}}
	fs.rules["r4"] = store.RuleRecord{ID: "r4", TemplateID: tmplID2, Field: "Side", Type: "choice", Params: map[string]any{"values": []any{"1"}}}
	fs.mixes[mixID] = store.MixRecord{ID: mixID, Name: "amend-only", Items: []model.MixItem{{TemplateID: tmplID2, Weight: 1}}}

	h := NewRouterWithRuns(fs, nil)
	rec := do(t, h, http.MethodPost, "/api/v1/runs/plan",
		`{"target_messages":10,"worker_count":1,"seed":1,"mix_id":"`+mixID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[planResp](t, rec)
	bin, ok := got.ByProtocol["BIN"]
	if !ok {
		t.Fatal("by_protocol missing BIN")
	}
	if bin.AvgMessageBytes != 0 || bin.EstPayloadBytes != 0 || bin.EstPcapBytes != 0 {
		t.Fatalf("BIN estimate = %+v, want zero (no referencable messages)", bin)
	}
}
