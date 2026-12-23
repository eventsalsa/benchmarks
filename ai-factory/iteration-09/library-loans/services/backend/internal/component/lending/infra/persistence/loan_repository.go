package persistence

import (
	"context"
	"errors"
	"time"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type LoanRepository struct {
	tx pgx.Tx
}

func NewLoanRepository(tx pgx.Tx) *LoanRepository {
	return &LoanRepository{tx: tx}
}

func (r *LoanRepository) Load(ctx context.Context, id string) (domain.LoanState, int64, error) {
	var state domain.LoanState
	var status string
	var returnedAt pgtype.Timestamptz
	var condition pgtype.Text
	var overdueDays, lateFeeCents pgtype.Int8
	var version int64
	err := r.tx.QueryRow(ctx, `
		SELECT copy_id::text, patron_id::text, checked_out_at, due_at, status,
		       returned_at, return_condition, overdue_days, late_fee_cents, version
		FROM loans WHERE loan_id = $1::uuid`, id,
	).Scan(&state.CopyID, &state.PatronID, &state.CheckedOutAt, &state.DueAt, &status,
		&returnedAt, &condition, &overdueDays, &lateFeeCents, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.LoanState{}, 0, cqrspersistence.ErrNotFound
	}
	if err != nil {
		return domain.LoanState{}, 0, err
	}
	state.ID = id
	state.Exists = true
	state.Status = domain.LoanStatus(status)
	if returnedAt.Valid {
		state.ReturnedAt = returnedAt.Time
	}
	if condition.Valid {
		state.Condition = condition.String
	}
	if overdueDays.Valid {
		state.OverdueDays = overdueDays.Int64
	}
	if lateFeeCents.Valid {
		state.LateFeeCents = lateFeeCents.Int64
	}
	return state, version, nil
}

func (r *LoanRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.LoanState) error {
	var returnedAt any
	var condition any
	var overdueDays any
	var lateFeeCents any
	if state.Status == domain.LoanStatusReturned {
		returnedAt = state.ReturnedAt
		condition = state.Condition
		overdueDays = state.OverdueDays
		lateFeeCents = state.LateFeeCents
	}
	if expectedVersion == 0 {
		_, err := r.tx.Exec(ctx, `
			INSERT INTO loans (
				loan_id, copy_id, patron_id, checked_out_at, due_at, status,
				returned_at, return_condition, overdue_days, late_fee_cents, version
			) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, 1)`,
			id, state.CopyID, state.PatronID, state.CheckedOutAt, state.DueAt, string(state.Status),
			returnedAt, condition, overdueDays, lateFeeCents,
		)
		return mapDBError(err)
	}
	tag, err := r.tx.Exec(ctx, `
		UPDATE loans SET
			status = $2,
			returned_at = $3,
			return_condition = $4,
			overdue_days = $5,
			late_fee_cents = $6,
			version = version + 1
		WHERE loan_id = $1::uuid AND version = $7`,
		id, string(state.Status), returnedAt, condition, overdueDays, lateFeeCents, expectedVersion,
	)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}

// CheckoutPrerequisites captures the cross-aggregate facts the loan decider needs.
type CheckoutPrerequisites struct {
	PatronExists    bool
	PatronSuspended bool
	CopyAvailable   bool
	CopyReserved    bool
}

// LoadCheckoutPrerequisites checks the patron and locks the copy row for the rest of the checkout transaction.
func LoadCheckoutPrerequisites(ctx context.Context, tx pgx.Tx, copyID, patronID string) (CheckoutPrerequisites, error) {
	var prereq CheckoutPrerequisites
	err := tx.QueryRow(ctx, `SELECT suspended FROM patrons WHERE patron_id = $1::uuid FOR SHARE`, patronID).Scan(&prereq.PatronSuspended)
	if err == nil {
		prereq.PatronExists = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return prereq, err
	}
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM copies WHERE copy_id = $1::uuid FOR UPDATE`, copyID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return prereq, nil
	}
	if err != nil {
		return prereq, err
	}
	prereq.CopyAvailable = domain.CopyStatus(status) == domain.CopyStatusAvailable
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM active_copy_loans WHERE copy_id = $1::uuid)`, copyID).Scan(&prereq.CopyReserved); err != nil {
		return prereq, err
	}
	return prereq, nil
}

// LoadLoanReturnedForCopyPolicy locks the loan row and reports whether the loan is already returned.
func LoadLoanReturnedForCopyPolicy(ctx context.Context, tx pgx.Tx, loanID string) (bool, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM loans WHERE loan_id = $1::uuid FOR SHARE`, loanID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return domain.LoanStatus(status) == domain.LoanStatusReturned, nil
}

// EnsureCopyOnLoan completes a pending checkout copy transition before a return is committed.
func EnsureCopyOnLoan(ctx context.Context, tx pgx.Tx, copyID, loanID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE copies SET
			status = $3,
			active_loan_id = $2::uuid,
			version = version + 1
		WHERE copy_id = $1::uuid AND status = $4`,
		copyID, loanID, string(domain.CopyStatusOnLoan), string(domain.CopyStatusAvailable),
	)
	return err
}

// ReserveCopy inserts the unique active-copy reservation row inside the checkout transaction.
func ReserveCopy(ctx context.Context, tx pgx.Tx, copyID, loanID string, now time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO active_copy_loans (copy_id, loan_id, created_at)
		VALUES ($1::uuid, $2::uuid, $3)`, copyID, loanID, now)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrCopyNotAvailable
		}
		return err
	}
	return nil
}

// ReleaseReservation deletes the active-copy reservation inside the return transaction.
func ReleaseReservation(ctx context.Context, tx pgx.Tx, loanID string) error {
	_, err := tx.Exec(ctx, `DELETE FROM active_copy_loans WHERE loan_id = $1::uuid`, loanID)
	return err
}
