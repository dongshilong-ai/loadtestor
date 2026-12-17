package store

import (
	"context"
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
