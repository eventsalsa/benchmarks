package cqrs

import (
	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

const lateFeeEntryColumns = `fee_id::text, copy_id::text, patron_id::text, return_ref,
	days_late, amount_cents, assessed_at`

func scanLateFeeEntry(row pgx.Row) (queries.LateFeeEntry, error) {
	var entry queries.LateFeeEntry
	if err := row.Scan(
		&entry.FeeID,
		&entry.CopyID,
		&entry.PatronID,
		&entry.ReturnRef,
		&entry.DaysLate,
		&entry.AmountCents,
		&entry.AssessedAt,
	); err != nil {
		return queries.LateFeeEntry{}, err
	}
	entry.AssessedAt = entry.AssessedAt.UTC()
	return entry, nil
}
