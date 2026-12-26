package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/library-loans/services/backend/internal/component/loans/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/loans/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/loans/public"
)

type OutboxPublishFunc func(ctx context.Context, tx pgx.Tx, topic, bc, msgType, eventID string, payload any) error

type LoanRepository struct {
	pool   *pgxpool.Pool
	outbox OutboxPublishFunc
}

func NewLoanRepository(pool *pgxpool.Pool, outbox OutboxPublishFunc) *LoanRepository {
	return &LoanRepository{pool: pool, outbox: outbox}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *LoanRepository) SyncPatronStatus(ctx context.Context, cmd public.SyncPatronStatus) error {
	ts := cmd.SyncedAt
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO loans.patron_refs (patron_id, status, version, synced_at)
			VALUES ($1, $2, 1, $3)
			ON CONFLICT (patron_id) DO UPDATE
			SET status = EXCLUDED.status,
			    version = loans.patron_refs.version + 1,
			    synced_at = EXCLUDED.synced_at
		`, cmd.PatronID, cmd.Status, ts)
		return err
	})
}

func (r *LoanRepository) SyncCopyStatus(ctx context.Context, cmd public.SyncCopyStatus) error {
	ts := cmd.SyncedAt
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO loans.copy_refs (copy_id, status, version, synced_at)
			VALUES ($1, $2, 1, $3)
			ON CONFLICT (copy_id) DO UPDATE
			SET status = EXCLUDED.status,
			    version = loans.copy_refs.version + 1,
			    synced_at = EXCLUDED.synced_at
		`, cmd.CopyID, cmd.Status, ts)
		return err
	})
}

func (r *LoanRepository) Checkout(ctx context.Context, cmd public.CheckoutCopy) error {
	now := time.Now().UTC()
	loanID := cmd.LoanID
	if loanID == "" {
		loanID = uuid.NewString()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var patronStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM loans.patron_refs WHERE patron_id = $1 FOR UPDATE`, cmd.PatronID).Scan(&patronStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrPatronNotEligible
			}
			return err
		}
		var copyStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM loans.copy_refs WHERE copy_id = $1 FOR UPDATE`, cmd.CopyID).Scan(&copyStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrCopyNotAvailable
			}
			return err
		}
		var activeCount int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM loans.loans WHERE patron_id = $1 AND status = 'active'`, cmd.PatronID).Scan(&activeCount); err != nil {
			return err
		}

		events, err := domain.Checkout(domain.InitialLoan(loanID), cmd.PatronID, cmd.CopyID, patronStatus, copyStatus, activeCount, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.CopyCheckedOut)

		_, err = tx.Exec(ctx, `
			INSERT INTO loans.loans
				(loan_id, patron_id, copy_id, status, checked_out_at, due_at, return_condition, days_overdue, late_fee_cents, version)
			VALUES ($1, $2, $3, 'active', $4, $5, '', 0, 0, 1)
		`, ev.LoanID, ev.PatronID, ev.CopyID, ev.CheckedOutAt, ev.DueAt)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrCopyAlreadyCheckedOut
			}
			return err
		}

		_, err = tx.Exec(ctx, `
			UPDATE loans.copy_refs
			SET status = 'checked_out', version = version + 1, synced_at = $2
			WHERE copy_id = $1
		`, ev.CopyID, ev.CheckedOutAt)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO loans.patron_loans
				(loan_id, patron_id, copy_id, status, checked_out_at, due_at, return_condition, days_overdue, late_fee_cents)
			VALUES ($1, $2, $3, 'active', $4, $5, '', 0, 0)
		`, ev.LoanID, ev.PatronID, ev.CopyID, ev.CheckedOutAt, ev.DueAt)
		if err != nil {
			return err
		}

		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicCopyCheckedOut, "loans", "CopyCheckedOut", uuid.NewString(), public.CopyCheckedOutContract{
				LoanID:       ev.LoanID,
				PatronID:     ev.PatronID,
				CopyID:       ev.CopyID,
				CheckedOutAt: ev.CheckedOutAt,
				DueAt:        ev.DueAt,
			})
		}
		return nil
	})
}

func (r *LoanRepository) Return(ctx context.Context, cmd public.ReturnCopy) error {
	returnedAt := time.Now().UTC()
	if cmd.ReturnedAt != nil && !cmd.ReturnedAt.IsZero() {
		returnedAt = cmd.ReturnedAt.UTC()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var l domain.Loan
		err := tx.QueryRow(ctx, `
			SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at, version
			FROM loans.loans
			WHERE loan_id = $1
			FOR UPDATE
		`, cmd.LoanID).Scan(&l.ID, &l.PatronID, &l.CopyID, &l.Status, &l.CheckedOutAt, &l.DueAt, &l.Version)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrLoanNotFound
			}
			return err
		}

		events, err := domain.Return(l, cmd.Condition, returnedAt)
		if err != nil {
			return err
		}

		var condition string
		var retTime time.Time
		var daysOverdue, lateFeeCents int64
		var feeEvent *eventsv1.LoanLateFeeIncurred

		for _, ev := range events {
			switch e := ev.(type) {
			case eventsv1.CopyReturnedIntact:
				condition = domain.ConditionIntact
				retTime = e.ReturnedAt
			case eventsv1.CopyReturnedDamaged:
				condition = domain.ConditionDamaged
				retTime = e.ReturnedAt
			case eventsv1.LoanLateFeeIncurred:
				daysOverdue = e.DaysOverdue
				lateFeeCents = e.AmountCents
				cp := e
				feeEvent = &cp
			}
		}

		tag, err := tx.Exec(ctx, `
			UPDATE loans.loans
			SET status = 'returned',
			    returned_at = $2,
			    return_condition = $3,
			    days_overdue = $4,
			    late_fee_cents = $5,
			    version = version + 1
			WHERE loan_id = $1 AND version = $6
		`, l.ID, retTime, condition, daysOverdue, lateFeeCents, l.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrLoanAlreadyReturned
		}

		nextCopyStatus := "available"
		if condition == domain.ConditionDamaged {
			nextCopyStatus = "quarantined"
		}
		if _, err := tx.Exec(ctx, `
			UPDATE loans.copy_refs
			SET status = $2, version = version + 1, synced_at = $3
			WHERE copy_id = $1
		`, l.CopyID, nextCopyStatus, retTime); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE loans.patron_loans
			SET status = 'returned',
			    returned_at = $2,
			    return_condition = $3,
			    days_overdue = $4,
			    late_fee_cents = $5
			WHERE loan_id = $1
		`, l.ID, retTime, condition, daysOverdue, lateFeeCents); err != nil {
			return err
		}

		if r.outbox != nil {
			topic := public.TopicCopyReturnedIntact
			msgType := "CopyReturnedIntact"
			if condition == domain.ConditionDamaged {
				topic = public.TopicCopyReturnedDamaged
				msgType = "CopyReturnedDamaged"
			}
			if err := r.outbox(ctx, tx, topic, "loans", msgType, uuid.NewString(), public.CopyReturnedContract{
				LoanID:     l.ID,
				PatronID:   l.PatronID,
				CopyID:     l.CopyID,
				Condition:  condition,
				ReturnedAt: retTime,
			}); err != nil {
				return err
			}
			if feeEvent != nil {
				if err := r.outbox(ctx, tx, public.TopicLoanLateFeeIncurred, "loans", "LoanLateFeeIncurred", uuid.NewString(), public.LoanLateFeeIncurredContract{
					LoanID:      feeEvent.LoanID,
					PatronID:    feeEvent.PatronID,
					CopyID:      feeEvent.CopyID,
					DaysOverdue: feeEvent.DaysOverdue,
					AmountCents: feeEvent.AmountCents,
					Currency:    feeEvent.Currency,
					AssessedAt:  feeEvent.AssessedAt,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *LoanRepository) GetLoan(ctx context.Context, loanID string) (public.LoanView, error) {
	var v public.LoanView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, return_condition, days_overdue, late_fee_cents
			FROM loans.patron_loans
			WHERE loan_id = $1
		`, loanID).Scan(
			&v.LoanID, &v.PatronID, &v.CopyID, &v.Status,
			&v.CheckedOutAt, &v.DueAt, &v.ReturnedAt, &v.ReturnCondition,
			&v.DaysOverdue, &v.LateFeeCents,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrLoanNotFound
		}
		return err
	})
	return v, err
}

func (r *LoanRepository) ListPatronLoans(ctx context.Context, patronID string) ([]public.LoanView, error) {
	var out []public.LoanView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, return_condition, days_overdue, late_fee_cents
			FROM loans.patron_loans
			WHERE patron_id = $1
			ORDER BY checked_out_at DESC
		`, patronID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v public.LoanView
			if err := rows.Scan(
				&v.LoanID, &v.PatronID, &v.CopyID, &v.Status,
				&v.CheckedOutAt, &v.DueAt, &v.ReturnedAt, &v.ReturnCondition,
				&v.DaysOverdue, &v.LateFeeCents,
			); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	if out == nil {
		out = []public.LoanView{}
	}
	return out, err
}
