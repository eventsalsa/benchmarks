package projections

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

// UpsertCopyCatalog writes the synchronous copy_catalog projection inside the
// write transaction.
func UpsertCopyCatalog(ctx context.Context, tx pgx.Tx, state domain.CopyState, updatedAt time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO copy_catalog (
			copy_id, isbn, title, status, current_loan_id, current_patron_id,
			due_at, checked_out_at, last_loan_id, last_borrower_id, returned_at, updated_at
		) VALUES (
			$1::uuid, $2, $3, $4, $5::uuid, $6::uuid,
			$7, $8, $9::uuid, $10::uuid, $11, $12
		)
		ON CONFLICT (copy_id) DO UPDATE SET
			isbn = EXCLUDED.isbn,
			title = EXCLUDED.title,
			status = EXCLUDED.status,
			current_loan_id = EXCLUDED.current_loan_id,
			current_patron_id = EXCLUDED.current_patron_id,
			due_at = EXCLUDED.due_at,
			checked_out_at = EXCLUDED.checked_out_at,
			last_loan_id = EXCLUDED.last_loan_id,
			last_borrower_id = EXCLUDED.last_borrower_id,
			returned_at = EXCLUDED.returned_at,
			updated_at = EXCLUDED.updated_at`,
		state.ID, state.ISBN, state.Title, string(state.Status),
		nullableUUID(state.LoanID), nullableUUID(state.PatronID),
		nullableTimestamp(state.DueAt), nullableTimestamp(state.CheckedOutAt),
		nullableUUID(state.LastLoanID), nullableUUID(state.LastBorrowerID),
		nullableTimestamp(state.ReturnedAt), updatedAt.UTC(),
	)
	return err
}

// ReadCopyCatalogEntry reads the copy_catalog entry inside the caller's
// read-only transaction.
func ReadCopyCatalogEntry(ctx context.Context, tx pgx.Tx, copyID string) (*queriesv1.CopyCatalogEntry, error) {
	var (
		isbn          string
		title         string
		status        string
		currentLoan   pgtype.Text
		currentPatron pgtype.Text
		dueAt         pgtype.Timestamptz
		checkedOutAt  pgtype.Timestamptz
		lastLoan      pgtype.Text
		lastBorrower  pgtype.Text
		returnedAt    pgtype.Timestamptz
		updatedAt     pgtype.Timestamptz
	)
	err := tx.QueryRow(ctx, `
		SELECT isbn, title, status, current_loan_id::text, current_patron_id::text,
		       due_at, checked_out_at, last_loan_id::text, last_borrower_id::text,
		       returned_at, updated_at
		FROM copy_catalog
		WHERE copy_id = $1::uuid`,
		copyID,
	).Scan(
		&isbn, &title, &status, &currentLoan, &currentPatron,
		&dueAt, &checkedOutAt, &lastLoan, &lastBorrower, &returnedAt, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, public.ErrCopyNotFound
	}
	if err != nil {
		return nil, err
	}
	return &queriesv1.CopyCatalogEntry{
		CopyId:          copyID,
		Isbn:            isbn,
		Title:           title,
		Status:          status,
		CurrentLoanId:   currentLoan.String,
		CurrentPatronId: currentPatron.String,
		DueAt:           formatTimestamp(dueAt),
		CheckedOutAt:    formatTimestamp(checkedOutAt),
		LastLoanId:      lastLoan.String,
		LastBorrowerId:  lastBorrower.String,
		ReturnedAt:      formatTimestamp(returnedAt),
		UpdatedAt:       formatTimestamp(updatedAt),
	}, nil
}

func formatTimestamp(ts pgtype.Timestamptz) string {
	if !ts.Valid {
		return ""
	}
	return ts.Time.UTC().Format(time.RFC3339Nano)
}

func nullableTimestamp(raw string) any {
	if raw == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil
	}
	return parsed
}

func nullableUUID(raw string) any {
	if raw == "" {
		return nil
	}
	return raw
}
