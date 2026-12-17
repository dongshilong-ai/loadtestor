package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type AggInterval struct {
	RunID         string
	IntervalStart time.Time
	Instrument    string
	ShardID       int
	Sent          int64
	Acked         int64
	Traded        int64
	Errors        int64
	AckP50        int64
	AckP90        int64
	AckP95        int64
	AckP99        int64
	AckMax        int64
	TradeP50      int64
	TradeP95      int64
	TradeP99      int64
}

func (db *DB) InsertAggIntervals(ctx context.Context, intervals []AggInterval) error {
	if len(intervals) == 0 {
		return nil
	}
	rows := make([][]any, len(intervals))
	for i, a := range intervals {
		rows[i] = []any{
			a.RunID, a.IntervalStart, a.Instrument, a.ShardID,
			a.Sent, a.Acked, a.Traded, a.Errors,
			a.AckP50, a.AckP90, a.AckP95, a.AckP99, a.AckMax,
			a.TradeP50, a.TradeP95, a.TradeP99,
		}
	}
	_, err := db.Pool.CopyFrom(ctx, pgx.Identifier{"agg_interval"},
		[]string{
			"run_id", "interval_start", "instrument", "shard_id",
			"sent", "acked", "traded", "errors",
			"ack_p50", "ack_p90", "ack_p95", "ack_p99", "ack_max",
			"trade_p50", "trade_p95", "trade_p99",
		},
		pgx.CopyFromRows(rows))
	return err
}