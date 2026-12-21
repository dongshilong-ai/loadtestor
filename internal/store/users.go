package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// WorkerUser is a configurable endpoint credential that workers lease before
// opening a session.
type WorkerUser struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Endpoint       string     `json:"endpoint"`
	Protocol       string     `json:"protocol"`
	Password       string     `json:"password,omitempty"`
	SenderCompID   string     `json:"sender_comp_id,omitempty"`
	TargetCompID   string     `json:"target_comp_id,omitempty"`
	Enabled        bool       `json:"enabled"`
	Status         string     `json:"status"`
	InUseBy        string     `json:"in_use_by,omitempty"`
	LeaseExpiresAt *time.Time `json:"lease_expires_at,omitempty"`
}

// NormalizeUserProtocol maps a client supplied protocol label to the canonical
// worker credential protocol key ("fix" or "bin").
func NormalizeUserProtocol(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fix":
		return "fix", true
	case "lme", "bin":
		return "bin", true
	default:
		return "", false
	}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

const userColumns = `id::text,name,endpoint,protocol,password,
	COALESCE(sender_comp_id,''),COALESCE(target_comp_id,''),enabled,status,
	COALESCE(in_use_by,''),lease_expires_at`

func scanUser(row pgx.Row) (WorkerUser, error) {
	var u WorkerUser
	var leaseAt pgtype.Timestamptz
	err := row.Scan(&u.ID, &u.Name, &u.Endpoint, &u.Protocol, &u.Password,
		&u.SenderCompID, &u.TargetCompID, &u.Enabled, &u.Status, &u.InUseBy, &leaseAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkerUser{}, ErrNotFound
	}
	if err != nil {
		return WorkerUser{}, err
	}
	u.LeaseExpiresAt = timePtr(leaseAt)
	return u, nil
}

func (db *DB) CreateUser(ctx context.Context, u WorkerUser) error {
	protocol, ok := NormalizeUserProtocol(u.Protocol)
	if !ok {
		return fmt.Errorf("invalid protocol %q", u.Protocol)
	}
	if u.Status == "" {
		u.Status = "AVAILABLE"
	}
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO worker_users(id,name,endpoint,protocol,password,sender_comp_id,target_comp_id,enabled,status,in_use_by,lease_expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		u.ID, u.Name, u.Endpoint, protocol, u.Password, nullIfEmpty(u.SenderCompID),
		nullIfEmpty(u.TargetCompID), u.Enabled, u.Status, nullIfEmpty(u.InUseBy), u.LeaseExpiresAt)
	if err != nil {
		return fmt.Errorf("insert worker user %s: %w", u.ID, err)
	}
	return nil
}

// CreateUsers inserts every user in a single transaction. Either all rows are
// written or none are.
func (db *DB) CreateUsers(ctx context.Context, users []WorkerUser) error {
	if len(users) == 0 {
		return nil
	}
	protocols := make([]string, len(users))
	for i, u := range users {
		protocol, ok := NormalizeUserProtocol(u.Protocol)
		if !ok {
			return fmt.Errorf("invalid protocol %q", u.Protocol)
		}
		protocols[i] = protocol
	}
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin worker users insert: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for i, u := range users {
		status := u.Status
		if status == "" {
			status = "AVAILABLE"
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO worker_users(id,name,endpoint,protocol,password,sender_comp_id,target_comp_id,enabled,status,in_use_by,lease_expires_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			u.ID, u.Name, u.Endpoint, protocols[i], u.Password, nullIfEmpty(u.SenderCompID),
			nullIfEmpty(u.TargetCompID), u.Enabled, status, nullIfEmpty(u.InUseBy), u.LeaseExpiresAt)
		if err != nil {
			return fmt.Errorf("insert worker user %s: %w", u.ID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit worker users insert: %w", err)
	}
	return nil
}

func (db *DB) GetUser(ctx context.Context, id string) (WorkerUser, error) {
	u, err := scanUser(db.Pool.QueryRow(ctx, `SELECT `+userColumns+` FROM worker_users WHERE id=$1`, id))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return WorkerUser{}, ErrNotFound
		}
		return WorkerUser{}, fmt.Errorf("get worker user %s: %w", id, err)
	}
	return u, nil
}

func (db *DB) ListUsers(ctx context.Context) ([]WorkerUser, error) {
	rows, err := db.Pool.Query(ctx, `SELECT `+userColumns+` FROM worker_users ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("list worker users: %w", err)
	}
	defer rows.Close()

	users := make([]WorkerUser, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan worker user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list worker users: %w", err)
	}
	return users, nil
}

func (db *DB) UpdateUser(ctx context.Context, u WorkerUser) error {
	protocol, ok := NormalizeUserProtocol(u.Protocol)
	if !ok {
		return fmt.Errorf("invalid protocol %q", u.Protocol)
	}
	tag, err := db.Pool.Exec(ctx, `
		UPDATE worker_users SET
			name=$2, endpoint=$3, protocol=$4,
			password=CASE WHEN $5='' THEN password ELSE $5 END,
			sender_comp_id=$6, target_comp_id=$7, enabled=$8, updated_at=now()
		WHERE id=$1`,
		u.ID, u.Name, u.Endpoint, protocol, u.Password,
		nullIfEmpty(u.SenderCompID), nullIfEmpty(u.TargetCompID), u.Enabled)
	if err != nil {
		return fmt.Errorf("update worker user %s: %w", u.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) DeleteUser(ctx context.Context, id string) error {
	tag, err := db.Pool.Exec(ctx, `DELETE FROM worker_users WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete worker user %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AddRunUsers records the selected credential pool for an execution. The
// protocol is taken from the credential itself, so callers only pass user IDs.
func (db *DB) AddRunUsers(ctx context.Context, runID string, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO run_users (run_id,user_id,protocol)
		SELECT $1, id, protocol FROM worker_users WHERE id = ANY($2)
		ON CONFLICT DO NOTHING`, runID, userIDs)
	if err != nil {
		return fmt.Errorf("add run %s users: %w", runID, err)
	}
	return nil
}

// ClaimUser atomically leases an enabled, available credential for the given
// protocol. When runID is set and the run has a selected user pool, only users
// from that pool are eligible; runs without a pool fall back to any user. It
// returns false when no credential is available.
func (db *DB) ClaimUser(ctx context.Context, runID, protocol, workerID string, lease time.Duration) (WorkerUser, bool, error) {
	protocol, ok := NormalizeUserProtocol(protocol)
	if !ok {
		return WorkerUser{}, false, fmt.Errorf("invalid protocol %q", protocol)
	}
	var runArg any
	if runID != "" {
		runArg = runID
	}
	u, err := scanUser(db.Pool.QueryRow(ctx, `
		UPDATE worker_users SET
			status='IN_USE', in_use_by=$2,
			lease_expires_at=now()+make_interval(secs => $3),
			updated_at=now()
		WHERE id = (
			SELECT wu.id FROM worker_users wu
			WHERE wu.protocol=$1 AND wu.enabled
			  AND (wu.status='AVAILABLE' OR wu.lease_expires_at < now())
			  AND (
			    NOT EXISTS (SELECT 1 FROM run_users ru WHERE ru.run_id=$4::uuid)
			    OR EXISTS (SELECT 1 FROM run_users ru WHERE ru.run_id=$4::uuid AND ru.user_id=wu.id)
			  )
			ORDER BY wu.name, wu.id
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING `+userColumns, protocol, workerID, lease.Seconds(), runArg))
	if errors.Is(err, ErrNotFound) {
		return WorkerUser{}, false, nil
	}
	if err != nil {
		return WorkerUser{}, false, fmt.Errorf("claim %s worker user: %w", protocol, err)
	}
	return u, true, nil
}

func (db *DB) ReleaseUser(ctx context.Context, id, workerID string) error {
	tag, err := db.Pool.Exec(ctx, `
		UPDATE worker_users SET status='AVAILABLE', in_use_by=NULL, lease_expires_at=NULL, updated_at=now()
		WHERE id=$1 AND in_use_by=$2`, id, workerID)
	if err != nil {
		return fmt.Errorf("release worker user %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
