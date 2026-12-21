package api

import (
	"net/http"
	"sort"
	"testing"

	"example.com/loadtest/internal/store"
)

const (
	fixUserA = "88888888-8888-4888-8888-888888888881"
	fixUserB = "88888888-8888-4888-8888-888888888882"
	binUserA = "88888888-8888-4888-8888-888888888883"
)

func seedRunUsers(fs *fakeStore) {
	fs.users[fixUserA] = store.WorkerUser{
		ID: fixUserA, Name: "fix-a", Endpoint: "fix-a:1", Protocol: "fix",
		Password: "p", Enabled: true, Status: "AVAILABLE",
	}
	fs.users[fixUserB] = store.WorkerUser{
		ID: fixUserB, Name: "fix-b", Endpoint: "fix-b:2", Protocol: "fix",
		Password: "p", Enabled: true, Status: "AVAILABLE",
	}
	fs.users[binUserA] = store.WorkerUser{
		ID: binUserA, Name: "bin-a", Endpoint: "bin-a:3", Protocol: "bin",
		Password: "p", Enabled: true, Status: "AVAILABLE",
	}
}

func TestCreateRunExplicitPerProtocolConfig(t *testing.T) {
	fs := newFakeStore()
	seedMixedPlanForRun(fs)
	seedRunUsers(fs)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"explicit","plan_id":"`+mixID+`","target_messages":400,`+
		`"fix_workers":2,"bin_workers":1,"fix_rate_per_worker":100,"bin_rate_per_worker":50,`+
		`"fix_user_ids":["`+fixUserA+`","`+fixUserB+`"],"bin_user_ids":["`+binUserA+`"],"seed":7}`)

	if got.Run.Protocol != "mixed" {
		t.Errorf("protocol = %q, want mixed", got.Run.Protocol)
	}
	if got.Run.FixWorkers != 2 || got.Run.BinWorkers != 1 {
		t.Errorf("workers = %d/%d, want fix 2 bin 1", got.Run.FixWorkers, got.Run.BinWorkers)
	}
	if got.Run.FixRatePerWorker != 100 || got.Run.BinRatePerWorker != 50 {
		t.Errorf("rates = %v/%v, want 100/50", got.Run.FixRatePerWorker, got.Run.BinRatePerWorker)
	}
	if got.Run.WorkerCount != 3 {
		t.Errorf("worker_count = %d, want 3", got.Run.WorkerCount)
	}
	if got.Run.RatePerWorker != 0 {
		t.Errorf("rate_per_worker = %v, want 0 for explicit runs", got.Run.RatePerWorker)
	}
	if got.Run.TargetRate != 250 {
		t.Errorf("target_rate = %v, want 250", got.Run.TargetRate)
	}
	if got.Run.DurationSec != 2 {
		t.Errorf("duration_sec = %d, want 2", got.Run.DurationSec)
	}
	if got.Run.TargetMessages != 400 {
		t.Errorf("target_messages = %d, want 400", got.Run.TargetMessages)
	}

	wantEndpoints := []string{"fix-a:1", "fix-b:2", "bin-a:3"}
	if len(got.Run.Endpoints) != len(wantEndpoints) {
		t.Fatalf("endpoints = %v, want %v", got.Run.Endpoints, wantEndpoints)
	}
	for i, want := range wantEndpoints {
		if got.Run.Endpoints[i] != want {
			t.Errorf("endpoint[%d] = %q, want %q", i, got.Run.Endpoints[i], want)
		}
	}

	storedUsers := fs.runUsers[got.Run.ID]
	sort.Strings(storedUsers)
	wantUsers := []string{fixUserA, fixUserB, binUserA}
	sort.Strings(wantUsers)
	if len(storedUsers) != len(wantUsers) {
		t.Fatalf("run users = %v, want %v", storedUsers, wantUsers)
	}
	for i := range wantUsers {
		if storedUsers[i] != wantUsers[i] {
			t.Errorf("run user[%d] = %q, want %q", i, storedUsers[i], wantUsers[i])
		}
	}

	shards := fs.shards[got.Run.ID]
	if len(shards) != 3 {
		t.Fatalf("shards = %d, want 3", len(shards))
	}
	shardIDs := map[int]bool{}
	perProto := map[string]int{}
	messages := map[string]int64{}
	rates := map[string]float64{}
	var totalRate float64
	for _, s := range shards {
		if shardIDs[s.ShardID] {
			t.Errorf("duplicate shard id %d", s.ShardID)
		}
		shardIDs[s.ShardID] = true
		perProto[s.Protocol]++
		messages[s.Protocol] += s.Count
		rates[s.Protocol] += s.Rate
		totalRate += s.Rate
	}
	if perProto["fix"] != 2 || perProto["bin"] != 1 {
		t.Errorf("shards by protocol = %v, want fix 2 / bin 1", perProto)
	}
	if messages["fix"] != 300 || messages["bin"] != 100 {
		t.Errorf("messages by protocol = %v, want fix 300 / bin 100", messages)
	}
	if rates["fix"] != 200 || rates["bin"] != 50 {
		t.Errorf("rates by protocol = %v, want fix 200 / bin 50", rates)
	}
	if totalRate != 250 {
		t.Errorf("total shard rate = %v, want 250", totalRate)
	}

	slices := fs.slices[got.Run.ID]
	if len(slices) != 3 {
		t.Fatalf("slices = %d, want 3", len(slices))
	}
}

func TestCreateRunExplicitValidation(t *testing.T) {
	makeBody := func(fixIDs, binIDs, extra string) string {
		return `{"name":"bad","plan_id":"` + mixID + `","target_messages":400,` +
			`"fix_user_ids":[` + fixIDs + `],"bin_user_ids":[` + binIDs + `],` + extra + `}`
	}
	ids := func(ids ...string) string {
		out := ""
		for i, id := range ids {
			if i > 0 {
				out += ","
			}
			out += `"` + id + `"`
		}
		return out
	}

	cases := []struct {
		name   string
		body   string
		status int
	}{
		{
			name: "unknown user",
			body: makeBody(ids(fixUserA, missingID), ids(binUserA),
				`"fix_workers":2,"bin_workers":1,"fix_rate_per_worker":100,"bin_rate_per_worker":50`),
			status: http.StatusBadRequest,
		},
		{
			name: "wrong protocol",
			body: makeBody(ids(fixUserA, binUserA), ids(binUserA),
				`"fix_workers":2,"bin_workers":1,"fix_rate_per_worker":100,"bin_rate_per_worker":50`),
			status: http.StatusBadRequest,
		},
		{
			name: "insufficient users",
			body: makeBody(ids(fixUserA), ids(binUserA),
				`"fix_workers":2,"bin_workers":1,"fix_rate_per_worker":100,"bin_rate_per_worker":50`),
			status: http.StatusUnprocessableEntity,
		},
		{
			name: "zero included rate",
			body: makeBody(ids(fixUserA, fixUserB), ids(binUserA),
				`"fix_workers":2,"bin_workers":1,"fix_rate_per_worker":0,"bin_rate_per_worker":50`),
			status: http.StatusUnprocessableEntity,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs := newFakeStore()
			seedMixedPlanForRun(fs)
			seedRunUsers(fs)
			svc := &fakeRunService{}
			h := NewRouterWithRuns(fs, svc)

			rec := do(t, h, http.MethodPost, "/api/v1/runs", tc.body)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tc.status, rec.Body)
			}
			if len(fs.runs) != 0 {
				t.Errorf("persisted %d runs, want 0", len(fs.runs))
			}
			if len(svc.started) != 0 {
				t.Errorf("Start called %d times, want 0", len(svc.started))
			}
		})
	}
}

func TestCreateRunExplicitRejectsDisabledUser(t *testing.T) {
	fs := newFakeStore()
	seedMixedPlanForRun(fs)
	seedRunUsers(fs)
	u := fs.users[fixUserA]
	u.Enabled = false
	fs.users[fixUserA] = u
	h := NewRouterWithRuns(fs, &fakeRunService{})

	rec := do(t, h, http.MethodPost, "/api/v1/runs",
		`{"name":"disabled","plan_id":"`+mixID+`","target_messages":400,`+
			`"fix_workers":1,"bin_workers":1,"fix_rate_per_worker":100,"bin_rate_per_worker":50,`+
			`"fix_user_ids":["`+fixUserA+`"],"bin_user_ids":["`+binUserA+`"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
	}
}
