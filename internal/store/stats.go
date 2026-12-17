package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type RunStats struct {
	RunID    string  `json:"run_id"`
	Messages int64   `json:"messages"`
	MeanMS   float64 `json:"mean_ms"`
	MinMS    float64 `json:"min_ms"`
	MaxMS    float64 `json:"max_ms"`
	P50MS    float64 `json:"p50_ms"`
	P80MS    float64 `json:"p80_ms"`
	P90MS    float64 `json:"p90_ms"`
	P99MS    float64 `json:"p99_ms"`
}

func (db *DB) UpsertRunStats(ctx context.Context, s RunStats) error {
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO run_stats(run_id,messages,mean_ms,min_ms,max_ms,p50_ms,p80_ms,p90_ms,p99_ms,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,now())
		ON CONFLICT (run_id) DO UPDATE SET
			messages=EXCLUDED.messages,
			mean_ms=EXCLUDED.mean_ms,
			min_ms=EXCLUDED.min_ms,
			max_ms=EXCLUDED.max_ms,
			p50_ms=EXCLUDED.p50_ms,
			p80_ms=EXCLUDED.p80_ms,
			p90_ms=EXCLUDED.p90_ms,
			p99_ms=EXCLUDED.p99_ms,
			updated_at=now()`,
		s.RunID, s.Messages, s.MeanMS, s.MinMS, s.MaxMS, s.P50MS, s.P80MS, s.P90MS, s.P99MS)
	if err != nil {
		return fmt.Errorf("upsert run %s stats: %w", s.RunID, err)
	}
	return nil
}

func (db *DB) GetRunStats(ctx context.Context, runID string) (RunStats, error) {
	var s RunStats
	err := db.Pool.QueryRow(ctx, `
		SELECT run_id::text,messages,
			COALESCE(mean_ms,0),COALESCE(min_ms,0),COALESCE(max_ms,0),
			COALESCE(p50_ms,0),COALESCE(p80_ms,0),COALESCE(p90_ms,0),COALESCE(p99_ms,0)
		FROM run_stats WHERE run_id=$1`, runID).
		Scan(&s.RunID, &s.Messages, &s.MeanMS, &s.MinMS, &s.MaxMS, &s.P50MS, &s.P80MS, &s.P90MS, &s.P99MS)
	if errors.Is(err, pgx.ErrNoRows) {
		return RunStats{}, ErrNotFound
	}
	if err != nil {
		return RunStats{}, fmt.Errorf("get run %s stats: %w", runID, err)
	}
	return s, nil
}
