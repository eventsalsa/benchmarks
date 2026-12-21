package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	persist "eventsalsa.dev/cqrs/persistence"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
)

// CopyStateRepository implements persistence.StateRepository[domain.CopyState]
// over an explicit pgx.Tx with optimistic concurrency control.
type CopyStateRepository struct {
	tx pgx.Tx
}

var _ persist.StateRepository[domain.CopyState] = (*CopyStateRepository)(nil)

// NewCopyStateRepository binds the Copy repository to an explicit transaction.
func NewCopyStateRepository(tx pgx.Tx) *CopyStateRepository {
	return &CopyStateRepository{tx: tx}
}

// Load reads the current Copy aggregate state and its version.
func (r *CopyStateRepository) Load(ctx context.Context, id string) (domain.CopyState, int64, error) {
	if !validUUID(id) {
		return domain.CopyState{}, 0, persist.ErrNotFound
	}
	var (
		version       int64
		isbn          string
		title         string
		status        string
		registeredAt  pgtype.Timestamptz
		checkedOutAt  pgtype.Timestamptz
		dueAt         pgtype.Timestamptz
		currentLoan   pgtype.Text
		currentPatron pgtype.Text
		lastLoan      pgtype.Text
		lastBorrower  pgtype.Text
		returnedAt    pgtype.Timestamptz
	)
	err := r.tx.QueryRow(ctx, `
		SELECT version, isbn, title, status, registered_at, checked_out_at, due_at,
		       current_loan_id::text, current_patron_id::text,
		       last_loan_id::text, last_borrower_id::text, returned_at
		FROM copies
		WHERE id = $1::uuid`,
		id,
	).Scan(
		&version, &isbn, &title, &status, &registeredAt, &checkedOutAt, &dueAt,
		&currentLoan, &currentPatron, &lastLoan, &lastBorrower, &returnedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CopyState{}, 0, persist.ErrNotFound
	}
	if err != nil {
		return domain.CopyState{}, 0, err
	}
	state := domain.CopyState{
		ID:             id,
		Registered:     true,
		ISBN:           isbn,
		Title:          title,
		Status:         domain.CopyStatus(status),
		RegisteredAt:   formatTimestamp(registeredAt),
		CheckedOutAt:   formatTimestamp(checkedOutAt),
		DueAt:          formatTimestamp(dueAt),
		LoanID:         currentLoan.String,
		PatronID:       currentPatron.String,
		LastLoanID:     lastLoan.String,
		LastBorrowerID: lastBorrower.String,
		ReturnedAt:     formatTimestamp(returnedAt),
	}
	return state, version, nil
}

// Save inserts (expectedVersion == 0) or updates guarded by WHERE version = $N.
func (r *CopyStateRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.CopyState) error {
	registeredAt, err := parseTimestamp(state.RegisteredAt)
	if err != nil {
		return err
	}
	checkedOutAt, err := nullableTimestamp(state.CheckedOutAt)
	if err != nil {
		return err
	}
	dueAt, err := nullableTimestamp(state.DueAt)
	if err != nil {
		return err
	}
	returnedAt, err := nullableTimestamp(state.ReturnedAt)
	if err != nil {
		return err
	}
	nextVersion := expectedVersion + 1
	if expectedVersion == 0 {
		_, err = r.tx.Exec(ctx, `
			INSERT INTO copies (
				id, version, isbn, title, status, registered_at, checked_out_at, due_at,
				current_loan_id, current_patron_id, last_loan_id, last_borrower_id, returned_at
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6, $7, $8,
				$9::uuid, $10::uuid, $11::uuid, $12::uuid, $13
			)`,
			id, nextVersion, state.ISBN, state.Title, string(state.Status), registeredAt,
			checkedOutAt, dueAt,
			nullableUUID(state.LoanID), nullableUUID(state.PatronID),
			nullableUUID(state.LastLoanID), nullableUUID(state.LastBorrowerID), returnedAt,
		)
		if err != nil {
			if isUniqueViolation(err) {
				return persist.ErrConcurrencyConflict
			}
			return err
		}
		return nil
	}
	tag, err := r.tx.Exec(ctx, `
		UPDATE copies SET
			version = $2, isbn = $3, title = $4, status = $5, registered_at = $6,
			checked_out_at = $7, due_at = $8, current_loan_id = $9::uuid,
			current_patron_id = $10::uuid, last_loan_id = $11::uuid,
			last_borrower_id = $12::uuid, returned_at = $13
		WHERE id = $1::uuid AND version = $14`,
		id, nextVersion, state.ISBN, state.Title, string(state.Status), registeredAt,
		checkedOutAt, dueAt,
		nullableUUID(state.LoanID), nullableUUID(state.PatronID),
		nullableUUID(state.LastLoanID), nullableUUID(state.LastBorrowerID), returnedAt,
		expectedVersion,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return persist.ErrConcurrencyConflict
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return persist.ErrConcurrencyConflict
	}
	return nil
}

func formatTimestamp(ts pgtype.Timestamptz) string {
	if !ts.Valid {
		return ""
	}
	return ts.Time.UTC().Format(time.RFC3339Nano)
}

func parseTimestamp(raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, err
	}
	return parsed, nil
}

func nullableTimestamp(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := parseTimestamp(raw)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func nullableUUID(raw string) any {
	if raw == "" {
		return nil
	}
	return raw
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
