package worker

import (
	"encoding/json"
	"fmt"
	"os"

	"example.com/loadtest/internal/model"
)

// LoadShard resolves the worker's shard from a spec value. When value names an
// existing file it is parsed as a JSON array of shards and completionIndex
// selects the entry (validated against the array bounds). Otherwise value is
// parsed as a single inline JSON shard, which keeps local/dev runs working.
func LoadShard(value string, completionIndex int) (model.Shard, error) {
	if value == "" {
		return model.Shard{}, fmt.Errorf("worker: empty shard spec")
	}

	if info, err := os.Stat(value); err == nil && !info.IsDir() {
		data, err := os.ReadFile(value)
		if err != nil {
			return model.Shard{}, fmt.Errorf("worker: read shard spec %s: %w", value, err)
		}
		var shards []model.Shard
		if err := json.Unmarshal(data, &shards); err != nil {
			return model.Shard{}, fmt.Errorf("worker: parse shard spec %s: %w", value, err)
		}
		if len(shards) == 0 {
			return model.Shard{}, fmt.Errorf("worker: shard spec %s contains no shards", value)
		}
		if completionIndex < 0 || completionIndex >= len(shards) {
			return model.Shard{}, fmt.Errorf("worker: completion index %d out of range [0,%d)", completionIndex, len(shards))
		}
		return shards[completionIndex], nil
	}

	var shard model.Shard
	if err := json.Unmarshal([]byte(value), &shard); err != nil {
		return model.Shard{}, fmt.Errorf("worker: parse inline shard spec: %w", err)
	}
	return shard, nil
}

func PlanShards(total int64, workers int, rate float64, seed int64) []model.Shard {
	if workers <= 0 || total <= 0 {
		return nil
	}
	if int64(workers) > total {
		workers = int(total)
	}

	base := total / int64(workers)
	rem := total % int64(workers)

	shards := make([]model.Shard, workers)
	var start int64
	for i := 0; i < workers; i++ {
		count := base
		if int64(i) < rem {
			count++
		}
		shards[i] = model.Shard{
			ID:         i,
			StartIndex: start,
			Count:      count,
			Rate:       rate * float64(count) / float64(total),
			Seed:       seed + int64(i),
		}
		start += count
	}
	return shards
}
