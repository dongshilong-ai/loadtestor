package worker

import (
	"math"
	"reflect"
	"testing"
)

func TestPlanShardsContiguous(t *testing.T) {
	shards := PlanShards(1000, 3, 100, 42)
	var sum int64
	for _, s := range shards {
		sum += s.Count
	}
	if sum != 1000 {
		t.Fatalf("sum=%d", sum)
	}
	if len(shards) == 0 || shards[0].StartIndex != 0 {
		t.Fatalf("first shard start=%v", shards)
	}
	for i := 1; i < len(shards); i++ {
		if shards[i].StartIndex != shards[i-1].EndIndex() {
			t.Fatal("gap/overlap")
		}
	}
	if last := shards[len(shards)-1]; last.EndIndex() != 1000 {
		t.Fatalf("last end=%d", last.EndIndex())
	}
}

func TestPlanShardsCountsDistribution(t *testing.T) {
	shards := PlanShards(1000, 3, 100, 42)
	want := []int64{334, 333, 333}
	if len(shards) != len(want) {
		t.Fatalf("len=%d", len(shards))
	}
	for i, s := range shards {
		if s.Count != want[i] {
			t.Fatalf("shard %d count=%d, want %d", i, s.Count, want[i])
		}
		if s.ID != i {
			t.Fatalf("shard %d id=%d", i, s.ID)
		}
		if s.RunID != "" {
			t.Fatalf("shard %d run id=%q", i, s.RunID)
		}
	}
}

func TestPlanShardsRatesSum(t *testing.T) {
	shards := PlanShards(1000, 3, 100, 42)
	var sum float64
	for _, s := range shards {
		sum += s.Rate
	}
	if math.Abs(sum-100) > 1e-9 {
		t.Fatalf("rate sum=%v", sum)
	}
	for _, s := range shards {
		want := 100 * float64(s.Count) / 1000
		if math.Abs(s.Rate-want) > 1e-9 {
			t.Fatalf("shard %d rate=%v want %v", s.ID, s.Rate, want)
		}
	}
}

func TestPlanShardsDeterministic(t *testing.T) {
	a := PlanShards(1000, 7, 250.5, 99)
	b := PlanShards(1000, 7, 250.5, 99)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("plans differ:\n%v\n%v", a, b)
	}
}

func TestPlanShardsEdgeCases(t *testing.T) {
	if got := PlanShards(100, 0, 10, 1); got != nil {
		t.Fatalf("workers=0: %v", got)
	}
	if got := PlanShards(100, -3, 10, 1); got != nil {
		t.Fatalf("workers<0: %v", got)
	}
	if got := PlanShards(0, 3, 10, 1); got != nil {
		t.Fatalf("total=0: %v", got)
	}
	if got := PlanShards(-5, 3, 10, 1); got != nil {
		t.Fatalf("total<0: %v", got)
	}

	shards := PlanShards(3, 10, 10, 1)
	if len(shards) != 3 {
		t.Fatalf("workers>total len=%d", len(shards))
	}
	for i, s := range shards {
		if s.Count != 1 {
			t.Fatalf("shard %d count=%d", i, s.Count)
		}
	}
}

func TestPlanShardsSeedsDistinct(t *testing.T) {
	shards := PlanShards(1000, 10, 100, 42)
	seen := make(map[int64]bool, len(shards))
	for _, s := range shards {
		if seen[s.Seed] {
			t.Fatalf("duplicate seed %d", s.Seed)
		}
		seen[s.Seed] = true
	}
}
