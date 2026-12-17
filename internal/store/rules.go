package store

import (
	"context"
	"encoding/json"
	"fmt"
)

type RuleRecord struct {
	ID         string         `json:"id"`
	TemplateID string         `json:"template_id"`
	Field      string         `json:"field"`
	Type       string         `json:"type"`
	Params     map[string]any `json:"params"`
}

func marshalParams(params map[string]any) ([]byte, error) {
	if params == nil {
		return []byte("{}"), nil
	}
	b, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal rule params: %w", err)
	}
	return b, nil
}

func (db *DB) CreateRule(ctx context.Context, r RuleRecord) error {
	params, err := marshalParams(r.Params)
	if err != nil {
		return err
	}
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO variation_rules(id,template_id,field,rule_type,params)
		VALUES($1,$2,$3,$4,$5::jsonb)`,
		r.ID, r.TemplateID, r.Field, r.Type, string(params))
	if err != nil {
		return fmt.Errorf("insert rule %s: %w", r.ID, err)
	}
	return nil
}

func (db *DB) ListRules(ctx context.Context, templateID string) ([]RuleRecord, error) {
	rows, err := db.Pool.Query(ctx, `
		SELECT id::text,template_id::text,field,rule_type,params
		FROM variation_rules WHERE template_id=$1 ORDER BY field,id`, templateID)
	if err != nil {
		return nil, fmt.Errorf("list rules for template %s: %w", templateID, err)
	}
	defer rows.Close()

	rules := make([]RuleRecord, 0)
	for rows.Next() {
		var r RuleRecord
		var params []byte
		if err := rows.Scan(&r.ID, &r.TemplateID, &r.Field, &r.Type, &params); err != nil {
			return nil, fmt.Errorf("scan rule: %w", err)
		}
		if err := json.Unmarshal(params, &r.Params); err != nil {
			return nil, fmt.Errorf("unmarshal rule %s params: %w", r.ID, err)
		}
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list rules for template %s: %w", templateID, err)
	}
	return rules, nil
}

func (db *DB) UpdateRule(ctx context.Context, r RuleRecord) error {
	params, err := marshalParams(r.Params)
	if err != nil {
		return err
	}
	tag, err := db.Pool.Exec(ctx, `
		UPDATE variation_rules SET template_id=$2,field=$3,rule_type=$4,params=$5::jsonb
		WHERE id=$1`,
		r.ID, r.TemplateID, r.Field, r.Type, string(params))
	if err != nil {
		return fmt.Errorf("update rule %s: %w", r.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) DeleteRule(ctx context.Context, id string) error {
	tag, err := db.Pool.Exec(ctx, `DELETE FROM variation_rules WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete rule %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
