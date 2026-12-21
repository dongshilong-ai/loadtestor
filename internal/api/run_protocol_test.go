package api

import (
	"net/http"
	"testing"
)

func TestCreateRunMixedProtocolsSplitsSlices(t *testing.T) {
	fs := newFakeStore()
	seedMixedPlanForRun(fs)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"mixed","plan_id":"`+mixID+`","target_messages":400,`+
		`"worker_count":4,"rate_per_worker":100,"endpoints":["a:1","b:2"],"seed":7}`)
	if got.Run.Protocol != "mixed" {
		t.Fatalf("run protocol = %q, want mixed", got.Run.Protocol)
	}
	if got.Run.TargetMessages != 400 {
		t.Errorf("target_messages = %d, want 400", got.Run.TargetMessages)
	}
	if got.Run.TargetRate != 400 {
		t.Errorf("target_rate = %v, want 400", got.Run.TargetRate)
	}
	if got.Run.DurationSec != 1 {
		t.Errorf("duration_sec = %d, want 1", got.Run.DurationSec)
	}
	if got.Run.WorkerCount != 4 || got.Run.RatePerWorker != 100 {
		t.Errorf("worker_count/rate_per_worker = %d/%v, want 4/100", got.Run.WorkerCount, got.Run.RatePerWorker)
	}

	slices := fs.slices[got.Run.ID]
	if len(slices) != 4 {
		t.Fatalf("slices = %d, want 4", len(slices))
	}
	sliceCounts := map[string]int{}
	messageCounts := map[string]int64{}
	var sliceRateSum float64
	for _, s := range slices {
		sliceCounts[s.Protocol]++
		messageCounts[s.Protocol] += s.MessageCount
		sliceRateSum += s.Rate
	}
	if sliceCounts["fix"] != 3 || sliceCounts["bin"] != 1 {
		t.Errorf("slices by protocol = %v, want fix 3 / bin 1", sliceCounts)
	}
	if messageCounts["fix"] != 300 || messageCounts["bin"] != 100 {
		t.Errorf("messages by protocol = %v, want fix 300 / bin 100", messageCounts)
	}
	if sliceRateSum != 400 {
		t.Errorf("slice rate sum = %v, want 400", sliceRateSum)
	}

	shards := fs.shards[got.Run.ID]
	if len(shards) != 4 {
		t.Fatalf("shards = %d, want 4", len(shards))
	}
	shardIDs := map[int]bool{}
	shardCounts := map[string]int{}
	var shardMessages int64
	var shardRateSum float64
	for _, s := range shards {
		if shardIDs[s.ShardID] {
			t.Errorf("duplicate shard id %d", s.ShardID)
		}
		shardIDs[s.ShardID] = true
		shardCounts[s.Protocol]++
		shardMessages += s.Count
		shardRateSum += s.Rate
	}
	if shardCounts["fix"] != 3 || shardCounts["bin"] != 1 {
		t.Errorf("shards by protocol = %v, want fix 3 / bin 1", shardCounts)
	}
	if shardMessages != 400 {
		t.Errorf("shard messages = %d, want 400", shardMessages)
	}
	if shardRateSum != 400 {
		t.Errorf("shard rate sum = %v, want 400", shardRateSum)
	}
}

func TestCreateRunProtocolFilterFixOnly(t *testing.T) {
	fs := newFakeStore()
	seedMixedPlanForRun(fs)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"fix-only","plan_id":"`+mixID+`","target_messages":400,`+
		`"worker_count":4,"rate_per_worker":100,"endpoints":["a:1"],"seed":7,"protocol":"fix"}`)
	if got.Run.Protocol != "fix" {
		t.Fatalf("run protocol = %q, want fix", got.Run.Protocol)
	}
	slices := fs.slices[got.Run.ID]
	if len(slices) != 4 {
		t.Fatalf("slices = %d, want 4", len(slices))
	}
	var messages int64
	for _, s := range slices {
		if s.Protocol != "fix" {
			t.Errorf("slice protocol = %q, want fix", s.Protocol)
		}
		messages += s.MessageCount
	}
	if messages != 400 {
		t.Errorf("fix messages = %d, want 400", messages)
	}
}

func TestCreateRunProtocolFilterAbsentIsUnprocessable(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	rec := do(t, h, http.MethodPost, "/api/v1/runs",
		`{"name":"bin","plan_id":"`+mixID+`","target_messages":100,"worker_count":1,`+
			`"rate_per_worker":5,"endpoints":["a:1"],"protocol":"lme"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if len(fs.runs) != 0 {
		t.Errorf("persisted %d runs, want 0", len(fs.runs))
	}
}

func TestCreateRunSingleProtocolMixUnchanged(t *testing.T) {
	fs := newFakeStore()
	seedPlanForRun(fs, 999)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"single","plan_id":"`+mixID+`","target_messages":100,`+
		`"worker_count":2,"rate_per_worker":50,"endpoints":["a:1"],"seed":3}`)
	if got.Run.Protocol != "fix" {
		t.Fatalf("run protocol = %q, want fix", got.Run.Protocol)
	}
	slices := fs.slices[got.Run.ID]
	if len(slices) != 2 {
		t.Fatalf("slices = %d, want 2", len(slices))
	}
	for _, s := range slices {
		if s.Protocol != "fix" || s.MessageCount != 50 {
			t.Errorf("slice = %+v, want fix/50", s)
		}
	}
	for _, s := range fs.shards[got.Run.ID] {
		if s.Protocol != "fix" {
			t.Errorf("shard %d protocol = %q, want fix", s.ShardID, s.Protocol)
		}
	}
}

func TestRunStatusIncludesShardProtocol(t *testing.T) {
	fs := newFakeStore()
	seedMixedPlanForRun(fs)
	h := NewRouterWithRuns(fs, &fakeRunService{})

	created := createRun(t, h, `{"name":"mixed","plan_id":"`+mixID+`","target_messages":400,`+
		`"worker_count":4,"rate_per_worker":100,"endpoints":["a:1"],"seed":7}`)
	rec := do(t, h, http.MethodGet, "/api/v1/runs/"+created.Run.ID+"/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[statusResp](t, rec)
	if len(got.Shards) != 4 {
		t.Fatalf("status shards = %d, want 4", len(got.Shards))
	}
	counts := map[string]int{}
	for _, s := range got.Shards {
		counts[s.Protocol]++
	}
	if counts["fix"] != 3 || counts["bin"] != 1 {
		t.Errorf("status shards by protocol = %v, want fix 3 / bin 1", counts)
	}
}

func TestCreateRunLegacyStillDefaultsToFix(t *testing.T) {
	fs := newFakeStore()
	h := NewRouterWithRuns(fs, &fakeRunService{})

	got := createRun(t, h, `{"name":"legacy","target_rate":10,"duration_sec":10,`+
		`"worker_count":2,"endpoints":["a:1"],"seed":1}`)
	if got.Run.Protocol != "fix" {
		t.Fatalf("run protocol = %q, want fix", got.Run.Protocol)
	}
	if len(fs.slices[got.Run.ID]) != 2 {
		t.Fatalf("slices = %d, want 2", len(fs.slices[got.Run.ID]))
	}
}
