package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type RunRecord struct {
	ID, Name, MixID string
	TargetRate      float64
	DurationSec     int
	WorkerCount     int
	Endpoints       []string
	Seed            int64
	State           string
}

func (db *DB) CreateRun(ctx context.Context, r RunRecord) error {
	endpoints, err := json.Marshal(r.Endpoints)
	if err != nil {
		return fmt.Errorf("marshal run endpoints: %w", err)
	}
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO runs(id,name,mix_id,target_rate,duration_sec,worker_count,endpoints,seed,state)
		VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,$7::jsonb,$8,$9)`,
		r.ID, r.Name, r.MixID, r.TargetRate, r.DurationSec, r.WorkerCount,
		string(endpoints), r.Seed, r.State)
	if err != nil {
		return fmt.Errorf("insert run %s: %w", r.ID, err)
	}
	return nil
}

func (db *DB) GetRun(ctx context.Context, id string) (RunRecord, error) {
	var r RunRecord
	var endpoints []byte
	err := db.Pool.QueryRow(ctx, `
		SELECT id::text,name,COALESCE(mix_id::text,''),target_rate,duration_sec,worker_count,endpoints,seed,state
		FROM runs WHERE id=$1`, id).
		Scan(&r.ID, &r.Name, &r.MixID, &r.TargetRate, &r.DurationSec, &r.WorkerCount,
			&endpoints, &r.Seed, &r.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return RunRecord{}, ErrNotFound
	}
	if err != nil {
		return RunRecord{}, fmt.Errorf("get run %s: %w", id, err)
	}
	if err := json.Unmarshal(endpoints, &r.Endpoints); err != nil {
		return RunRecord{}, fmt.Errorf("unmarshal run endpoints: %w", err)
	}
	return r, nil
}

func (db *DB) UpdateRunState(ctx context.Context, id, state string) error {
	tag, err := db.Pool.Exec(ctx, `UPDATE runs SET state=$2 WHERE id=$1`, id, state)
	if err != nil {
		return fmt.Errorf("update run %s state: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type ShardRecord struct {
	RunID      string
	ShardID    int
	StartIndex int64
	Count      int64
	Rate       float64
	State      string
	WorkerPod  string
}

func (db *DB) InsertShards(ctx context.Context, shards []ShardRecord) error {
	if len(shards) == 0 {
		return nil
	}
	rows := make([][]any, len(shards))
	for i, s := range shards {
		rows[i] = []any{s.RunID, s.ShardID, s.StartIndex, s.Count, s.Rate, s.State, s.WorkerPod}
	}
	_, err := db.Pool.CopyFrom(ctx, pgx.Identifier{"run_shards"},
		[]string{"run_id", "shard_id", "start_index", "msg_count", "rate", "state", "worker_pod"},
		pgx.CopyFromRows(rows))
	if err != nil {
		return fmt.Errorf("insert run shards: %w", err)
	}
	return nil
}

func (db *DB) ListShards(ctx context.Context, runID string) ([]ShardRecord, error) {
	rows, err := db.Pool.Query(ctx, `
		SELECT run_id::text,shard_id,start_index,msg_count,rate,state,COALESCE(worker_pod,'')
		FROM run_shards WHERE run_id=$1 ORDER BY shard_id`, runID)
	if err != nil {
		return nil, fmt.Errorf("query run %s shards: %w", runID, err)
	}
	defer rows.Close()
	var shards []ShardRecord
	for rows.Next() {
		var s ShardRecord
		if err := rows.Scan(&s.RunID, &s.ShardID, &s.StartIndex, &s.Count, &s.Rate,
			&s.State, &s.WorkerPod); err != nil {
			return nil, fmt.Errorf("scan run %s shard: %w", runID, err)
		}
		shards = append(shards, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list run %s shards: %w", runID, err)
	}
	return shards, nil
}
