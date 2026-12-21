package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
)

type queryExecer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type CopyRepository struct {
	db queryExecer
}

var _ cqrspersistence.StateRepository[domain.Copy] = (*CopyRepository)(nil)

func NewCopyRepository(db queryExecer) *CopyRepository {
	return &CopyRepository{db: db}
}

func (r *CopyRepository) Load(ctx context.Context, id string) (domain.Copy, int64, error) {
	var title, isbn, status, activeLoanID string
	var version int64
	err := r.db.QueryRow(
		ctx,
		`SELECT title, isbn, status, active_loan_id, version FROM lending.copies WHERE copy_id = $1`,
		id,
	).Scan(&title, &isbn, &status, &activeLoanID, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Copy{}, 0, cqrspersistence.ErrNotFound
	}
	if err != nil {
		return domain.Copy{}, 0, fmt.Errorf("load copy %s: %w", id, err)
	}

	state := domain.Copy{
		CopyID:       id,
		Title:        title,
		ISBN:         isbn,
		Status:       domain.CopyStatus(status),
		ActiveLoanID: activeLoanID,
		Loans:        make(map[string]domain.LoanRecord),
		Reservations: make(map[string]domain.ReservationRecord),
		Version:      version,
	}

	loans, err := r.loadLoans(ctx, id)
	if err != nil {
		return domain.Copy{}, 0, err
	}
	state.Loans = loans

	reservations, err := r.loadReservations(ctx, id)
	if err != nil {
		return domain.Copy{}, 0, err
	}
	state.Reservations = reservations

	return state, version, nil
}

func (r *CopyRepository) loadLoans(ctx context.Context, copyID string) (map[string]domain.LoanRecord, error) {
	rows, err := r.db.Query(
		ctx,
		`SELECT loan_id, patron_id, checked_out_at, due_at, returned_at FROM lending.loans WHERE copy_id = $1`,
		copyID,
	)
	if err != nil {
		return nil, fmt.Errorf("load loans for copy %s: %w", copyID, err)
	}
	defer rows.Close()

	loans := make(map[string]domain.LoanRecord)
	for rows.Next() {
		var loanID, patronID string
		var checkedOutAt, dueAt, returnedAt pgtype.Timestamptz
		if scanErr := rows.Scan(&loanID, &patronID, &checkedOutAt, &dueAt, &returnedAt); scanErr != nil {
			return nil, fmt.Errorf("scan loan for copy %s: %w", copyID, scanErr)
		}
		record := domain.LoanRecord{
			LoanID:       loanID,
			PatronID:     patronID,
			CheckedOutAt: checkedOutAt.Time,
			DueAt:        dueAt.Time,
		}
		if returnedAt.Valid {
			record.ReturnedAt = returnedAt.Time
		}
		loans[loanID] = record
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate loans for copy %s: %w", copyID, rows.Err())
	}
	return loans, nil
}

func (r *CopyRepository) loadReservations(ctx context.Context, copyID string) (map[string]domain.ReservationRecord, error) {
	rows, err := r.db.Query(
		ctx,
		`SELECT reservation_id, patron_id, status, queue_position, reserved_at, ready_at, cancelled_at, fulfilled_at
		 FROM lending.reservations WHERE copy_id = $1`,
		copyID,
	)
	if err != nil {
		return nil, fmt.Errorf("load reservations for copy %s: %w", copyID, err)
	}
	defer rows.Close()

	reservations := make(map[string]domain.ReservationRecord)
	for rows.Next() {
		var reservationID, patronID, status string
		var queuePosition int64
		var reservedAt, readyAt, cancelledAt, fulfilledAt pgtype.Timestamptz
		if scanErr := rows.Scan(
			&reservationID, &patronID, &status, &queuePosition,
			&reservedAt, &readyAt, &cancelledAt, &fulfilledAt,
		); scanErr != nil {
			return nil, fmt.Errorf("scan reservation for copy %s: %w", copyID, scanErr)
		}
		record := domain.ReservationRecord{
			ReservationID: reservationID,
			CopyID:        copyID,
			PatronID:      patronID,
			Status:        domain.ReservationStatus(status),
			QueuePosition: queuePosition,
		}
		if reservedAt.Valid {
			record.ReservedAt = reservedAt.Time
		}
		if readyAt.Valid {
			record.ReadyAt = readyAt.Time
		}
		if cancelledAt.Valid {
			record.CancelledAt = cancelledAt.Time
		}
		if fulfilledAt.Valid {
			record.FulfilledAt = fulfilledAt.Time
		}
		reservations[reservationID] = record
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("iterate reservations for copy %s: %w", copyID, rows.Err())
	}
	return reservations, nil
}

func (r *CopyRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.Copy) error {
	if expectedVersion < 0 {
		return cqrspersistence.ErrInvalidVersion
	}
	if err := r.saveCopyRow(ctx, id, expectedVersion, state); err != nil {
		return err
	}
	for loanID, record := range state.Loans {
		var returnedAt any
		if !record.ReturnedAt.IsZero() {
			returnedAt = record.ReturnedAt
		}
		_, err := r.db.Exec(
			ctx,
			`INSERT INTO lending.loans (copy_id, loan_id, patron_id, checked_out_at, due_at, returned_at)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (copy_id, loan_id) DO UPDATE SET
			   patron_id = EXCLUDED.patron_id,
			   checked_out_at = EXCLUDED.checked_out_at,
			   due_at = EXCLUDED.due_at,
			   returned_at = EXCLUDED.returned_at`,
			id, loanID, record.PatronID, record.CheckedOutAt, record.DueAt, returnedAt,
		)
		if err != nil {
			return mapWriteError(err)
		}
	}
	for reservationID, record := range state.Reservations {
		_, err := r.db.Exec(
			ctx,
			`INSERT INTO lending.reservations (
			   reservation_id, copy_id, patron_id, status, queue_position,
			   reserved_at, ready_at, cancelled_at, fulfilled_at
			 )
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			 ON CONFLICT (reservation_id) DO UPDATE SET
			   copy_id = EXCLUDED.copy_id,
			   patron_id = EXCLUDED.patron_id,
			   status = EXCLUDED.status,
			   queue_position = EXCLUDED.queue_position,
			   reserved_at = EXCLUDED.reserved_at,
			   ready_at = EXCLUDED.ready_at,
			   cancelled_at = EXCLUDED.cancelled_at,
			   fulfilled_at = EXCLUDED.fulfilled_at`,
			reservationID, id, record.PatronID, string(record.Status), record.QueuePosition,
			record.ReservedAt, nullableTime(record.ReadyAt), nullableTime(record.CancelledAt), nullableTime(record.FulfilledAt),
		)
		if err != nil {
			return mapWriteError(err)
		}
	}
	return nil
}

func (r *CopyRepository) saveCopyRow(ctx context.Context, id string, expectedVersion int64, state domain.Copy) error {
	if expectedVersion == 0 {
		_, err := r.db.Exec(
			ctx,
			`INSERT INTO lending.copies (copy_id, title, isbn, status, active_loan_id, version)
			 VALUES ($1, $2, $3, $4, $5, 1)`,
			id, state.Title, state.ISBN, string(state.Status), state.ActiveLoanID,
		)
		return mapWriteError(err)
	}

	tag, err := r.db.Exec(
		ctx,
		`UPDATE lending.copies
		 SET title = $3, isbn = $4, status = $5, active_loan_id = $6, version = $2 + 1
		 WHERE copy_id = $1 AND version = $2`,
		id, expectedVersion, state.Title, state.ISBN, string(state.Status), state.ActiveLoanID,
	)
	if err != nil {
		return mapWriteError(err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func mapWriteError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return err
}
