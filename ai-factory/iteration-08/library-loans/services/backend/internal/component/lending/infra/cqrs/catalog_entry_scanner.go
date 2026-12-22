package cqrs

import (
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

const catalogEntryColumns = `copy_id::text, isbn, title, daily_late_fee_cents, max_loan_days,
	status, COALESCE(borrower_patron_id::text, ''), due_at`

func scanCatalogEntry(row pgx.Row) (queries.CatalogEntry, error) {
	var entry queries.CatalogEntry
	var borrowerPatronID string
	var dueAt pgtype.Timestamptz
	if err := row.Scan(
		&entry.CopyID,
		&entry.ISBN,
		&entry.Title,
		&entry.DailyLateFeeCents,
		&entry.MaxLoanDays,
		&entry.Status,
		&borrowerPatronID,
		&dueAt,
	); err != nil {
		return queries.CatalogEntry{}, err
	}
	entry.BorrowerPatronID = borrowerPatronID
	if dueAt.Valid {
		t := dueAt.Time.UTC()
		entry.DueAt = &t
	}
	return entry, nil
}
