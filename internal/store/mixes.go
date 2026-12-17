package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"example.com/loadtest/internal/model"

	"github.com/jackc/pgx/v5"
)

type MixRecord struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Items []model.MixItem `json:"items"`
}

func marshalItems(items []model.MixItem) ([]byte, error) {
	if items == nil {
		items = []model.MixItem{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("marshal mix items: %w", err)
	}
	return b, nil
}

func (db *DB) CreateMix(ctx context.Context, m MixRecord) error {
	items, err := marshalItems(m.Items)
	if err != nil {
		return err
	}
	_, err = db.Pool.Exec(ctx,
		`INSERT INTO mixes(id,name,items) VALUES($1,$2,$3::jsonb)`,
		m.ID, m.Name, string(items))
	if err != nil {
		return fmt.Errorf("insert mix %s: %w", m.ID, err)
	}
	return nil
}

func (db *DB) GetMix(ctx context.Context, id string) (MixRecord, error) {
	var m MixRecord
	var items []byte
	err := db.Pool.QueryRow(ctx,
		`SELECT id::text,name,items FROM mixes WHERE id=$1`, id).
		Scan(&m.ID, &m.Name, &items)
	if errors.Is(err, pgx.ErrNoRows) {
		return MixRecord{}, ErrNotFound
	}
	if err != nil {
		return MixRecord{}, fmt.Errorf("get mix %s: %w", id, err)
	}
	if err := json.Unmarshal(items, &m.Items); err != nil {
		return MixRecord{}, fmt.Errorf("unmarshal mix %s items: %w", id, err)
	}
	return m, nil
}

func (db *DB) ListMixes(ctx context.Context) ([]MixRecord, error) {
	rows, err := db.Pool.Query(ctx, `SELECT id::text,name,items FROM mixes ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list mixes: %w", err)
	}
	defer rows.Close()

	mixes := make([]MixRecord, 0)
	for rows.Next() {
		var m MixRecord
		var items []byte
		if err := rows.Scan(&m.ID, &m.Name, &items); err != nil {
			return nil, fmt.Errorf("scan mix: %w", err)
		}
		if err := json.Unmarshal(items, &m.Items); err != nil {
			return nil, fmt.Errorf("unmarshal mix %s items: %w", m.ID, err)
		}
		mixes = append(mixes, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list mixes: %w", err)
	}
	return mixes, nil
}

func (db *DB) UpdateMix(ctx context.Context, m MixRecord) error {
	items, err := marshalItems(m.Items)
	if err != nil {
		return err
	}
	tag, err := db.Pool.Exec(ctx,
		`UPDATE mixes SET name=$2,items=$3::jsonb WHERE id=$1`,
		m.ID, m.Name, string(items))
	if err != nil {
		return fmt.Errorf("update mix %s: %w", m.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) DeleteMix(ctx context.Context, id string) error {
	tag, err := db.Pool.Exec(ctx, `DELETE FROM mixes WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete mix %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
