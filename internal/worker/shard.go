package worker

import "example.com/loadtest/internal/model"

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
