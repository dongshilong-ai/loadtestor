package store

import (
	"context"
	"fmt"
	"time"
)

const (
	eventDefaultLimit = 50
	eventMaxLimit     = 500
)

type EventRecord struct {
	ID      int64     `json:"id"`
	RunID   string    `json:"run_id"`
	ShardID int       `json:"shard_id"`
	TS      time.Time `json:"ts"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// AddEvent inserts a run event. If TS is zero the current time is used.
func (db *DB) AddEvent(ctx context.Context, e EventRecord) error {
	ts := e.TS
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO run_events(run_id,shard_id,ts,level,message)
		VALUES($1,$2,$3,$4,$5)`, e.RunID, e.ShardID, ts, e.Level, e.Message)
	if err != nil {
		return fmt.Errorf("insert event for run %s: %w", e.RunID, err)
	}
	return nil
}

// ListEvents returns a run's events newest first. A non-positive limit uses the
// default of 50, and limits above 500 are capped.
func (db *DB) ListEvents(ctx context.Context, runID string, limit int) ([]EventRecord, error) {
	if limit <= 0 {
		limit = eventDefaultLimit
	}
	if limit > eventMaxLimit {
		limit = eventMaxLimit
	}
	rows, err := db.Pool.Query(ctx, `
		SELECT id,run_id::text,COALESCE(shard_id,0),COALESCE(ts,now()),
		       COALESCE(level,''),COALESCE(message,'')
		FROM run_events WHERE run_id=$1
		ORDER BY ts DESC, id DESC LIMIT $2`, runID, limit)
	if err != nil {
		return nil, fmt.Errorf("query events for run %s: %w", runID, err)
	}
	defer rows.Close()

	events := make([]EventRecord, 0)
	for rows.Next() {
		var e EventRecord
		if err := rows.Scan(&e.ID, &e.RunID, &e.ShardID, &e.TS, &e.Level, &e.Message); err != nil {
			return nil, fmt.Errorf("scan event for run %s: %w", runID, err)
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list events for run %s: %w", runID, err)
	}
	return events, nil
}
