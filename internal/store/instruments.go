package store

import (
	"context"
	"encoding/json"
	"fmt"
)

func (db *DB) ListInstruments(ctx context.Context) ([]string, error) {
	rows, err := db.Pool.Query(ctx, `SELECT symbol FROM instruments ORDER BY symbol`)
	if err != nil {
		return nil, fmt.Errorf("list instruments: %w", err)
	}
	defer rows.Close()

	symbols := make([]string, 0)
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("scan instrument: %w", err)
		}
		symbols = append(symbols, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list instruments: %w", err)
	}
	return symbols, nil
}

func (db *DB) GetInstrumentCatalog(ctx context.Context) (map[string]map[string]any, error) {
	rows, err := db.Pool.Query(ctx, `SELECT symbol, catalog FROM instruments`)
	if err != nil {
		return nil, fmt.Errorf("query instrument catalog: %w", err)
	}
	defer rows.Close()

	catalog := make(map[string]map[string]any)
	for rows.Next() {
		var symbol string
		var raw []byte
		if err := rows.Scan(&symbol, &raw); err != nil {
			return nil, fmt.Errorf("scan instrument catalog: %w", err)
		}
		fields := map[string]any{}
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("unmarshal instrument %s catalog: %w", symbol, err)
		}
		catalog[symbol] = fields
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query instrument catalog: %w", err)
	}
	return catalog, nil
}
