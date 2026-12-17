package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type TemplateRecord struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Body     string `json:"body"`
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

func (db *DB) ListTemplates(ctx context.Context) ([]TemplateRecord, error) {
	rows, err := db.Pool.Query(ctx,
		`SELECT id::text,name,protocol,body FROM templates ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()

	templates := make([]TemplateRecord, 0)
	for rows.Next() {
		var t TemplateRecord
		if err := rows.Scan(&t.ID, &t.Name, &t.Protocol, &t.Body); err != nil {
			return nil, fmt.Errorf("scan template: %w", err)
		}
		templates = append(templates, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	return templates, nil
}

func (db *DB) UpdateTemplate(ctx context.Context, t TemplateRecord) error {
	tag, err := db.Pool.Exec(ctx,
		`UPDATE templates SET name=$2,protocol=$3,body=$4 WHERE id=$1`,
		t.ID, t.Name, t.Protocol, t.Body)
	if err != nil {
		return fmt.Errorf("update template %s: %w", t.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) DeleteTemplate(ctx context.Context, id string) error {
	tag, err := db.Pool.Exec(ctx, `DELETE FROM templates WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete template %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
