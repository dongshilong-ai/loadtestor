package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type TemplateRecord struct {
	ID, Name, Protocol, Body string
}

var ErrNotFound = pgx.ErrNoRows

func (db *DB) CreateTemplate(ctx context.Context, t TemplateRecord) error {
	_, err := db.Pool.Exec(ctx,
		`INSERT INTO templates(id,name,protocol,body) VALUES($1,$2,$3,$4)`,
		t.ID, t.Name, t.Protocol, t.Body)
	if err != nil {
		return fmt.Errorf("insert template %s: %w", t.ID, err)
	}
	return nil
}

func (db *DB) GetTemplate(ctx context.Context, id string) (TemplateRecord, error) {
	var t TemplateRecord
	err := db.Pool.QueryRow(ctx,
		`SELECT id::text,name,protocol,body FROM templates WHERE id=$1`, id).
		Scan(&t.ID, &t.Name, &t.Protocol, &t.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, fmt.Errorf("get template %s: %w", id, err)
	}
	return t, nil
}
