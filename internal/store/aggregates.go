package store

import (
	"context"
	"fmt"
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

func (db *DB) UpsertAggIntervals(ctx context.Context, intervals []AggInterval) error {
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
	columns := []string{
		"run_id", "interval_start", "instrument", "shard_id",
		"sent", "acked", "traded", "errors",
		"ack_p50", "ack_p90", "ack_p95", "ack_p99", "ack_max",
		"trade_p50", "trade_p95", "trade_p99",
	}

	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin agg_interval upsert: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE _stg_agg_interval (LIKE agg_interval) ON COMMIT DROP`); err != nil {
		return fmt.Errorf("create agg_interval staging table: %w", err)
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"_stg_agg_interval"}, columns, pgx.CopyFromRows(rows)); err != nil {
		return fmt.Errorf("stage agg_interval rows: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO agg_interval SELECT * FROM _stg_agg_interval
		ON CONFLICT (run_id, interval_start, instrument, shard_id) DO UPDATE SET
			sent = EXCLUDED.sent, acked = EXCLUDED.acked, traded = EXCLUDED.traded,
			errors = EXCLUDED.errors, ack_p50 = EXCLUDED.ack_p50, ack_p90 = EXCLUDED.ack_p90,
			ack_p95 = EXCLUDED.ack_p95, ack_p99 = EXCLUDED.ack_p99, ack_max = EXCLUDED.ack_max,
			trade_p50 = EXCLUDED.trade_p50, trade_p95 = EXCLUDED.trade_p95,
			trade_p99 = EXCLUDED.trade_p99`); err != nil {
		return fmt.Errorf("upsert agg_interval rows: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit agg_interval upsert: %w", err)
	}
	return nil
}
