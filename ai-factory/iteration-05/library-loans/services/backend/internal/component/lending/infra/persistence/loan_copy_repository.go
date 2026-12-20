package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
)

// LoanCopyRepository persists aggregate state through an explicit pgx.Tx.
type LoanCopyRepository struct {
	tx pgx.Tx
}

// NewLoanCopyRepository binds a repository to an explicit transaction.
func NewLoanCopyRepository(tx pgx.Tx) *LoanCopyRepository {
	return &LoanCopyRepository{tx: tx}
}

// Load reads the current state and version for id.
func (r *LoanCopyRepository) Load(ctx context.Context, id string) (domain.LoanCopy, int64, error) {
	var (
		state               domain.LoanCopy
		version             int64
		activeLoanID        sql.NullString
		borrowerID          sql.NullString
		lastReturnedLoanID  sql.NullString
		lastReturnCondition sql.NullString
		quarantineReason    sql.NullString
		updatedAt           time.Time
	)
	err := r.tx.QueryRow(ctx, `
		SELECT copy_id, version, isbn, title, status, active_loan_id, borrower_id,
		       last_returned_loan_id, last_return_condition, quarantine_reason,
		       cataloged_by, updated_at
		FROM lending.loan_copies
		WHERE copy_id = $1
	`, id).Scan(
		&state.CopyID,
		&version,
		&state.ISBN,
		&state.Title,
		&state.Status,
		&activeLoanID,
		&borrowerID,
		&lastReturnedLoanID,
		&lastReturnCondition,
		&quarantineReason,
		&state.CatalogedBy,
		&updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.LoanCopy{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.LoanCopy{}, 0, fmt.Errorf("load loan copy %q: %w", id, err)
	}
	state.ActiveLoanID = activeLoanID.String
	state.BorrowerID = borrowerID.String
	state.LastReturnedLoanID = lastReturnedLoanID.String
	state.LastReturnCondition = lastReturnCondition.String
	state.QuarantineReason = quarantineReason.String
	state.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
	return state, version, nil
}

// Save inserts a new aggregate at version 1 or updates with WHERE version = expectedVersion.
func (r *LoanCopyRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.LoanCopy) error {
	updatedAt, err := state.UpdatedAtTime()
	if err != nil {
		return fmt.Errorf("parse updated_at for %q: %w", id, err)
	}
	if expectedVersion == 0 {
		_, execErr := r.tx.Exec(ctx, `
			INSERT INTO lending.loan_copies (
				copy_id, version, isbn, title, status, active_loan_id, borrower_id,
				last_returned_loan_id, last_return_condition, quarantine_reason,
				cataloged_by, updated_at
			) VALUES ($1, 1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`,
			id,
			state.ISBN,
			state.Title,
			string(state.Status),
			nullableString(state.ActiveLoanID),
			nullableString(state.BorrowerID),
			nullableString(state.LastReturnedLoanID),
			nullableString(state.LastReturnCondition),
			nullableString(state.QuarantineReason),
			state.CatalogedBy,
			updatedAt,
		)
		if execErr == nil {
			return nil
		}
		if isUniqueViolation(execErr) {
			return persistence.ErrConcurrencyConflict
		}
		return fmt.Errorf("insert loan copy %q: %w", id, execErr)
	}

	tag, execErr := r.tx.Exec(ctx, `
		UPDATE lending.loan_copies
		SET version = $2,
		    isbn = $3,
		    title = $4,
		    status = $5,
		    active_loan_id = $6,
		    borrower_id = $7,
		    last_returned_loan_id = $8,
		    last_return_condition = $9,
		    quarantine_reason = $10,
		    cataloged_by = $11,
		    updated_at = $12
		WHERE copy_id = $1 AND version = $13
	`,
		id,
		expectedVersion+1,
		state.ISBN,
		state.Title,
		string(state.Status),
		nullableString(state.ActiveLoanID),
		nullableString(state.BorrowerID),
		nullableString(state.LastReturnedLoanID),
		nullableString(state.LastReturnCondition),
		nullableString(state.QuarantineReason),
		state.CatalogedBy,
		updatedAt,
		expectedVersion,
	)
	if execErr != nil {
		return fmt.Errorf("update loan copy %q: %w", id, execErr)
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
