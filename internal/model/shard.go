package model

type Shard struct {
	RunID      string  `json:"run_id"`
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	Seed       int64   `json:"seed"`
}

func (s Shard) EndIndex() int64 {
	return s.StartIndex + s.Count
}
