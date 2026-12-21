package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type SliceRecord struct {
	ID           int64      `json:"id"`
	RunID        string     `json:"run_id"`
	PlanID       string     `json:"plan_id"`
	Username     string     `json:"username"`
	Protocol     string     `json:"protocol"`
	Endpoint     string     `json:"endpoint"`
	MessageStart int64      `json:"message_start"`
	MessageCount int64      `json:"message_count"`
	Rate         float64    `json:"rate"`
	Seed         int64      `json:"seed"`
	Status       string     `json:"status"`
	ClaimedBy    string     `json:"claimed_by"`
	ClaimedAt    *time.Time `json:"claimed_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	Attempts     int        `json:"attempts"`
}

func (db *DB) CreateSlices(ctx context.Context, slices []SliceRecord) error {
	if len(slices) == 0 {
		return nil
	}
	rows := make([][]any, len(slices))
	for i, s := range slices {
		var planID any
		if s.PlanID != "" {
			planID = s.PlanID
		}
		rows[i] = []any{s.RunID, planID, s.Username, s.Protocol, s.Endpoint, s.MessageStart, s.MessageCount, s.Rate, s.Seed, "PENDING"}
	}
	_, err := db.Pool.CopyFrom(ctx, pgx.Identifier{"run_slices"},
		[]string{"run_id", "plan_id", "username", "protocol", "endpoint", "message_start", "message_count", "rate", "seed", "status"},
		pgx.CopyFromRows(rows))
	if err != nil {
		return fmt.Errorf("insert run slices: %w", err)
	}
	return nil
}

func (db *DB) ClaimSlice(ctx context.Context, runID, workerID string) (SliceRecord, bool, error) {
	var s SliceRecord
	var planID, claimedBy string
	var claimedAt, completedAt pgtype.Timestamptz
	err := db.Pool.QueryRow(ctx, `
		UPDATE run_slices SET status='CLAIMED', claimed_by=$2, claimed_at=now(), attempts=attempts+1
		WHERE id = (SELECT id FROM run_slices WHERE run_id=$1 AND status='PENDING'
		            ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id,run_id::text,COALESCE(plan_id::text,''),username,protocol,endpoint,message_start,
		          message_count,rate,seed,status,COALESCE(claimed_by,''),claimed_at,completed_at,attempts`,
		runID, workerID).
		Scan(&s.ID, &s.RunID, &planID, &s.Username, &s.Protocol, &s.Endpoint, &s.MessageStart, &s.MessageCount,
			&s.Rate, &s.Seed, &s.Status, &claimedBy, &claimedAt, &completedAt, &s.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return SliceRecord{}, false, nil
	}
	if err != nil {
		return SliceRecord{}, false, fmt.Errorf("claim slice for run %s: %w", runID, err)
	}
	s.PlanID = planID
	s.ClaimedBy = claimedBy
	s.ClaimedAt = timePtr(claimedAt)
	s.CompletedAt = timePtr(completedAt)
	return s, true, nil
}

func (db *DB) CompleteSlice(ctx context.Context, runID string, sliceID int64, status string) error {
	if status != "DONE" && status != "FAILED" {
		return fmt.Errorf("invalid slice status %q", status)
	}
	tag, err := db.Pool.Exec(ctx, `
		UPDATE run_slices SET status=$3, completed_at=now() WHERE id=$2 AND run_id=$1`,
		runID, sliceID, status)
	if err != nil {
		return fmt.Errorf("complete slice %d for run %s: %w", sliceID, runID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReleaseSlice returns a claimed slice to the pending pool so another worker
// can claim it. Only the worker holding the claim may release it.
func (db *DB) ReleaseSlice(ctx context.Context, runID string, sliceID int64, workerID string) error {
	tag, err := db.Pool.Exec(ctx, `
		UPDATE run_slices SET status='PENDING', claimed_by=NULL, claimed_at=NULL
		WHERE id=$2 AND run_id=$1 AND claimed_by=$3`,
		runID, sliceID, workerID)
	if err != nil {
		return fmt.Errorf("release slice %d for run %s: %w", sliceID, runID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type SliceStatus struct {
	Total     int64   `json:"total"`
	Pending   int64   `json:"pending"`
	Claimed   int64   `json:"claimed"`
	Done      int64   `json:"done"`
	Failed    int64   `json:"failed"`
	Processed int64   `json:"processed"`
	Percent   float64 `json:"percent"`
}

func (db *DB) SliceStatus(ctx context.Context, runID string) (SliceStatus, error) {
	var s SliceStatus
	err := db.Pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE status='PENDING'),
		       count(*) FILTER (WHERE status='CLAIMED'),
		       count(*) FILTER (WHERE status='DONE'),
		       count(*) FILTER (WHERE status='FAILED')
		FROM run_slices WHERE run_id=$1`, runID).
		Scan(&s.Total, &s.Pending, &s.Claimed, &s.Done, &s.Failed)
	if err != nil {
		return SliceStatus{}, fmt.Errorf("slice status for run %s: %w", runID, err)
	}
	s.Processed = s.Done + s.Failed
	if s.Total > 0 {
		s.Percent = 100 * float64(s.Processed) / float64(s.Total)
	}
	return s, nil
}
