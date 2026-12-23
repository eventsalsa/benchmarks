package persistence

import (
	"context"
	"errors"
	"time"

	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// CountPatronLateFees counts distinct loans with eligible persisted late fees in the suspension window.
// It locks the patron row so the suspension_cleared_at baseline cannot change before the state load.
func CountPatronLateFees(ctx context.Context, tx pgx.Tx, patronID string, triggeredAt time.Time) (int64, error) {
	var clearedAt pgtype.Timestamptz
	err := tx.QueryRow(ctx, `
		SELECT suspension_cleared_at
		FROM patrons
		WHERE patron_id = $1::uuid
		FOR UPDATE`, patronID,
	).Scan(&clearedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	rows, err := tx.Query(ctx, `
		SELECT loan_id::text, assessed_at
		FROM late_fees
		WHERE patron_id = $1::uuid
		  AND assessed_at >= $2
		  AND assessed_at <= $3
		ORDER BY loan_id, assessed_at`, patronID, domain.SuspensionWindowStart(triggeredAt), triggeredAt,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var records []domain.LateFeeRecord
	for rows.Next() {
		var record domain.LateFeeRecord
		if err := rows.Scan(&record.LoanID, &record.AssessedAt); err != nil {
			return 0, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var baseline time.Time
	if clearedAt.Valid {
		baseline = clearedAt.Time
	}
	return domain.CountEligibleLateFees(records, triggeredAt, baseline), nil
}
