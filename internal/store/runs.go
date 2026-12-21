package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type RunRecord struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	MixID            string     `json:"mix_id"`
	Username         string     `json:"username"`
	Protocol         string     `json:"protocol"`
	TargetRate       float64    `json:"target_rate"`
	TargetMessages   int64      `json:"target_messages"`
	DurationSec      int        `json:"duration_sec"`
	RatePerWorker    float64    `json:"rate_per_worker"`
	WorkerCount      int        `json:"worker_count"`
	FixWorkers       int        `json:"fix_workers"`
	BinWorkers       int        `json:"bin_workers"`
	FixRatePerWorker float64    `json:"fix_rate_per_worker"`
	BinRatePerWorker float64    `json:"bin_rate_per_worker"`
	Endpoints        []string   `json:"endpoints"`
	Seed             int64      `json:"seed"`
	State            string     `json:"state"`
	StartedAt        *time.Time `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at"`
}

func timePtr(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time
	return &t
}

func (db *DB) CreateRun(ctx context.Context, r RunRecord) error {
	endpoints, err := json.Marshal(r.Endpoints)
	if err != nil {
		return fmt.Errorf("marshal run endpoints: %w", err)
	}
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO runs(id,name,mix_id,username,protocol,target_rate,target_messages,duration_sec,rate_per_worker,worker_count,
			fix_workers,bin_workers,fix_rate_per_worker,bin_rate_per_worker,endpoints,seed,state)
		VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,$16,$17)`,
		r.ID, r.Name, r.MixID, r.Username, r.Protocol, r.TargetRate, r.TargetMessages, r.DurationSec, r.RatePerWorker, r.WorkerCount,
		r.FixWorkers, r.BinWorkers, r.FixRatePerWorker, r.BinRatePerWorker, string(endpoints), r.Seed, r.State)
	if err != nil {
		return fmt.Errorf("insert run %s: %w", r.ID, err)
	}
	return nil
}

func (db *DB) GetRun(ctx context.Context, id string) (RunRecord, error) {
	var r RunRecord
	var endpoints []byte
	var startedAt, finishedAt pgtype.Timestamptz
	err := db.Pool.QueryRow(ctx, `
		SELECT id::text,name,COALESCE(mix_id::text,''),username,protocol,target_rate,target_messages,duration_sec,rate_per_worker,worker_count,
			fix_workers,bin_workers,fix_rate_per_worker,bin_rate_per_worker,endpoints,seed,state,started_at,finished_at
		FROM runs WHERE id=$1`, id).
		Scan(&r.ID, &r.Name, &r.MixID, &r.Username, &r.Protocol, &r.TargetRate, &r.TargetMessages, &r.DurationSec, &r.RatePerWorker,
			&r.WorkerCount, &r.FixWorkers, &r.BinWorkers, &r.FixRatePerWorker, &r.BinRatePerWorker,
			&endpoints, &r.Seed, &r.State, &startedAt, &finishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return RunRecord{}, ErrNotFound
	}
	if err != nil {
		return RunRecord{}, fmt.Errorf("get run %s: %w", id, err)
	}
	r.StartedAt = timePtr(startedAt)
	r.FinishedAt = timePtr(finishedAt)
	if err := json.Unmarshal(endpoints, &r.Endpoints); err != nil {
		return RunRecord{}, fmt.Errorf("unmarshal run endpoints: %w", err)
	}
	return r, nil
}

func (db *DB) ListRuns(ctx context.Context) ([]RunRecord, error) {
	rows, err := db.Pool.Query(ctx, `
		SELECT id::text,name,COALESCE(mix_id::text,''),username,protocol,target_rate,target_messages,duration_sec,rate_per_worker,worker_count,
			fix_workers,bin_workers,fix_rate_per_worker,bin_rate_per_worker,endpoints,seed,state,started_at,finished_at
		FROM runs ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()

	runs := make([]RunRecord, 0)
	for rows.Next() {
		var r RunRecord
		var endpoints []byte
		var startedAt, finishedAt pgtype.Timestamptz
		if err := rows.Scan(&r.ID, &r.Name, &r.MixID, &r.Username, &r.Protocol, &r.TargetRate, &r.TargetMessages, &r.DurationSec,
			&r.RatePerWorker, &r.WorkerCount, &r.FixWorkers, &r.BinWorkers, &r.FixRatePerWorker, &r.BinRatePerWorker,
			&endpoints, &r.Seed, &r.State, &startedAt, &finishedAt); err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}
		r.StartedAt = timePtr(startedAt)
		r.FinishedAt = timePtr(finishedAt)
		if err := json.Unmarshal(endpoints, &r.Endpoints); err != nil {
			return nil, fmt.Errorf("unmarshal run endpoints: %w", err)
		}
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return runs, nil
}

func (db *DB) UpdateRunState(ctx context.Context, id, state string) error {
	tag, err := db.Pool.Exec(ctx, `
		UPDATE runs SET
			state=$2,
			started_at=COALESCE(started_at, CASE WHEN $2='RUNNING' THEN now() END),
			finished_at=CASE WHEN $2 IN ('COMPLETED','FAILED','STOPPED') THEN now() ELSE finished_at END
		WHERE id=$1`, id, state)
	if err != nil {
		return fmt.Errorf("update run %s state: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type ShardRecord struct {
	RunID      string  `json:"run_id"`
	ShardID    int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	State      string  `json:"state"`
	WorkerPod  string  `json:"worker_pod"`
	Protocol   string  `json:"protocol"`
}

func (db *DB) InsertShards(ctx context.Context, shards []ShardRecord) error {
	if len(shards) == 0 {
		return nil
	}
	rows := make([][]any, len(shards))
	for i, s := range shards {
		rows[i] = []any{s.RunID, s.ShardID, s.StartIndex, s.Count, s.Rate, s.State, s.WorkerPod, s.Protocol}
	}
	_, err := db.Pool.CopyFrom(ctx, pgx.Identifier{"run_shards"},
		[]string{"run_id", "shard_id", "start_index", "msg_count", "rate", "state", "worker_pod", "protocol"},
		pgx.CopyFromRows(rows))
	if err != nil {
		return fmt.Errorf("insert run shards: %w", err)
	}
	return nil
}

func (db *DB) ListShards(ctx context.Context, runID string) ([]ShardRecord, error) {
	rows, err := db.Pool.Query(ctx, `
		SELECT run_id::text,shard_id,start_index,msg_count,rate,state,COALESCE(worker_pod,''),protocol
		FROM run_shards WHERE run_id=$1 ORDER BY shard_id`, runID)
	if err != nil {
		return nil, fmt.Errorf("query run %s shards: %w", runID, err)
	}
	defer rows.Close()
	var shards []ShardRecord
	for rows.Next() {
		var s ShardRecord
		if err := rows.Scan(&s.RunID, &s.ShardID, &s.StartIndex, &s.Count, &s.Rate,
			&s.State, &s.WorkerPod, &s.Protocol); err != nil {
			return nil, fmt.Errorf("scan run %s shard: %w", runID, err)
		}
		shards = append(shards, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list run %s shards: %w", runID, err)
	}
	return shards, nil
}
