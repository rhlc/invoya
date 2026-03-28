package invoice

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NextNumber generates the next invoice number atomically.
// Format: INV-YYYY-NNNN (e.g., INV-2026-0042).
// Uses UPDATE...RETURNING to avoid race conditions and gaps.
func NextNumber(ctx context.Context, db *pgxpool.Pool, ownerID uuid.UUID) (string, error) {
	var number string
	err := db.QueryRow(ctx, `
		UPDATE owners
		SET invoice_counter = CASE
			WHEN invoice_year = EXTRACT(YEAR FROM NOW())::INT THEN invoice_counter + 1
			ELSE 1
		END,
		invoice_year = EXTRACT(YEAR FROM NOW())::INT
		WHERE id = $1
		RETURNING 'INV-' || invoice_year || '-' || LPAD(invoice_counter::TEXT, 4, '0')
	`, ownerID).Scan(&number)
	if err != nil {
		return "", fmt.Errorf("generating invoice number: %w", err)
	}
	return number, nil
}
