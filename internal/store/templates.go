package store

import (
	"context"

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
	return err
}

func (db *DB) GetTemplate(ctx context.Context, id string) (TemplateRecord, error) {
	var t TemplateRecord
	err := db.Pool.QueryRow(ctx,
		`SELECT id::text,name,protocol,body FROM templates WHERE id=$1`, id).
		Scan(&t.ID, &t.Name, &t.Protocol, &t.Body)
	if err == pgx.ErrNoRows {
		return t, ErrNotFound
	}
	return t, err
}