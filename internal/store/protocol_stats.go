package store

import (
	"context"
	"fmt"
)

type ProtocolStats struct {
	RunID    string  `json:"run_id"`
	Protocol string  `json:"protocol"`
	Messages int64   `json:"messages"`
	MeanMS   float64 `json:"mean_ms"`
	MinMS    float64 `json:"min_ms"`
	MaxMS    float64 `json:"max_ms"`
	P50MS    float64 `json:"p50_ms"`
	P80MS    float64 `json:"p80_ms"`
	P90MS    float64 `json:"p90_ms"`
	P99MS    float64 `json:"p99_ms"`
}

func (db *DB) UpsertProtocolStats(ctx context.Context, s ProtocolStats) error {
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO run_protocol_stats(run_id,protocol,messages,mean_ms,min_ms,max_ms,p50_ms,p80_ms,p90_ms,p99_ms,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,now())
		ON CONFLICT (run_id, protocol) DO UPDATE SET
			messages=EXCLUDED.messages,
			mean_ms=EXCLUDED.mean_ms,
			min_ms=EXCLUDED.min_ms,
			max_ms=EXCLUDED.max_ms,
			p50_ms=EXCLUDED.p50_ms,
			p80_ms=EXCLUDED.p80_ms,
			p90_ms=EXCLUDED.p90_ms,
			p99_ms=EXCLUDED.p99_ms,
			updated_at=now()`,
		s.RunID, s.Protocol, s.Messages, s.MeanMS, s.MinMS, s.MaxMS, s.P50MS, s.P80MS, s.P90MS, s.P99MS)
	if err != nil {
		return fmt.Errorf("upsert run %s %s stats: %w", s.RunID, s.Protocol, err)
	}
	return nil
}

func (db *DB) ListProtocolStats(ctx context.Context, runID string) ([]ProtocolStats, error) {
	rows, err := db.Pool.Query(ctx, `
		SELECT run_id::text,protocol,messages,
			COALESCE(mean_ms,0),COALESCE(min_ms,0),COALESCE(max_ms,0),
			COALESCE(p50_ms,0),COALESCE(p80_ms,0),COALESCE(p90_ms,0),COALESCE(p99_ms,0)
		FROM run_protocol_stats WHERE run_id=$1 ORDER BY protocol`, runID)
	if err != nil {
		return nil, fmt.Errorf("list run %s protocol stats: %w", runID, err)
	}
	defer rows.Close()

	out := []ProtocolStats{}
	for rows.Next() {
		var s ProtocolStats
		if err := rows.Scan(&s.RunID, &s.Protocol, &s.Messages,
			&s.MeanMS, &s.MinMS, &s.MaxMS,
			&s.P50MS, &s.P80MS, &s.P90MS, &s.P99MS); err != nil {
			return nil, fmt.Errorf("scan run %s protocol stats: %w", runID, err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list run %s protocol stats: %w", runID, err)
	}
	return out, nil
}
