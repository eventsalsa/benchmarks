package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/persistence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
	lendingeventsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/events/v1"
	lendingqueriesv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

// OutboxWriter writes integration contract messages inside an active pgx.Tx.
type OutboxWriter interface {
	PublishTx(ctx context.Context, tx pgx.Tx, topic string, msgType string, bc string, eventID string, payload []byte) error
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type Repo struct {
	pool   *pgxpool.Pool
	outbox OutboxWriter
}

func NewRepo(pool *pgxpool.Pool, outbox OutboxWriter) *Repo {
	return &Repo{pool: pool, outbox: outbox}
}

func (r *Repo) Adapter() persistence.Adapter[domain.Loan, any] {
	return persistence.NewAdapter(
		func(ctx context.Context, id string, decide func(state domain.Loan) ([]any, error)) error {
			return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
				state, expectedVersion, err := r.loadTx(ctx, tx, id)
				if errors.Is(err, persistence.ErrNotFound) {
					state = domain.InitialLoan(id)
					expectedVersion = 0
				} else if err != nil {
					return err
				}

				emitted, err := decide(state)
				if err != nil {
					return err
				}
				if len(emitted) == 0 {
					return nil
				}

				next := state
				for _, ev := range emitted {
					next = domain.EvolveLoan(next, ev)
				}
				for _, ev := range emitted {
					if err := r.applyEventTx(ctx, tx, expectedVersion, next, ev); err != nil {
						return err
					}
					expectedVersion++
				}
				return nil
			})
		},
	)
}

func (r *Repo) loadTx(ctx context.Context, tx pgx.Tx, id string) (domain.Loan, int64, error) {
	var (
		l          domain.Loan
		status     string
		returnedAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at,
		       returned_at, damaged, overdue_days, version
		FROM lending.loans
		WHERE loan_id = $1
		FOR UPDATE
	`, id).Scan(
		&l.ID, &l.PatronID, &l.CopyID, &status, &l.CheckedOutAt, &l.DueAt,
		&returnedAt, &l.Damaged, &l.OverdueDays, &l.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Loan{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Loan{}, 0, err
	}
	l.Status = domain.LoanStatus(status)
	if returnedAt != nil {
		l.ReturnedAt = *returnedAt
	}
	return l, l.Version, nil
}

func (r *Repo) applyEventTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, next domain.Loan, ev any) error {
	switch e := ev.(type) {
	case events.CopyCheckedOut:
		_, err := tx.Exec(ctx, `
			INSERT INTO lending.loans (loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, damaged, overdue_days, version)
			VALUES ($1, $2, $3, $4, $5, $6, NULL, FALSE, 0, $7)
		`, e.LoanID, e.PatronID, e.CopyID, string(domain.LoanStatusActive), e.CheckedOutAt, e.DueAt, next.Version)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrCopyAlreadyChecked
			}
			return fmt.Errorf("insert loan: %w", err)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO lending.patron_loans (loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, damaged, overdue_days)
			VALUES ($1, $2, $3, $4, $5, $6, NULL, FALSE, 0)
		`, e.LoanID, e.PatronID, e.CopyID, string(domain.LoanStatusActive), e.CheckedOutAt, e.DueAt)
		if err != nil {
			return err
		}
		if r.outbox != nil {
			payload, err := proto.Marshal(&lendingeventsv1.CopyCheckedOut{
				LoanId:       e.LoanID,
				PatronId:     e.PatronID,
				CopyId:       e.CopyID,
				CheckedOutAt: timestamppb.New(e.CheckedOutAt),
				DueAt:        timestamppb.New(e.DueAt),
			})
			if err != nil {
				return err
			}
			if err := r.outbox.PublishTx(ctx, tx, lendingeventsv1.TopicCopyCheckedOut, "CopyCheckedOut", "lending", e.LoanID, payload); err != nil {
				return err
			}
		}
		return nil

	case events.CopyReturned:
		tag, err := tx.Exec(ctx, `
			UPDATE lending.loans
			SET status = $2, returned_at = $3, damaged = $4, overdue_days = $5, version = $6
			WHERE loan_id = $1 AND version = $7
		`, e.LoanID, string(domain.LoanStatusReturned), e.ReturnedAt, e.Damaged, e.OverdueDays, next.Version, expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE lending.patron_loans
			SET status = $2, returned_at = $3, damaged = $4, overdue_days = $5
			WHERE loan_id = $1
		`, e.LoanID, string(domain.LoanStatusReturned), e.ReturnedAt, e.Damaged, e.OverdueDays)
		if err != nil {
			return err
		}
		if r.outbox != nil {
			payload, err := proto.Marshal(&lendingeventsv1.CopyReturned{
				LoanId:      e.LoanID,
				PatronId:    e.PatronID,
				CopyId:      e.CopyID,
				ReturnedAt:  timestamppb.New(e.ReturnedAt),
				Damaged:     e.Damaged,
				OverdueDays: e.OverdueDays,
			})
			if err != nil {
				return err
			}
			if err := r.outbox.PublishTx(ctx, tx, lendingeventsv1.TopicCopyReturned, "CopyReturned", "lending", e.LoanID, payload); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("unsupported loan event %T", ev)
	}
}

func (r *Repo) GetLoan(ctx context.Context, loanID string) (*lendingqueriesv1.LoanView, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		v            lendingqueriesv1.LoanView
		checkedOutAt time.Time
		dueAt        time.Time
		returnedAt   *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, damaged, overdue_days
		FROM lending.patron_loans WHERE loan_id = $1
	`, loanID).Scan(
		&v.LoanId, &v.PatronId, &v.CopyId, &v.Status, &checkedOutAt, &dueAt, &returnedAt, &v.Damaged, &v.OverdueDays,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrLoanNotFound
	}
	if err != nil {
		return nil, err
	}
	v.CheckedOutAt = timestamppb.New(checkedOutAt)
	v.DueAt = timestamppb.New(dueAt)
	if returnedAt != nil {
		v.ReturnedAt = timestamppb.New(*returnedAt)
	}
	return &v, nil
}

func (r *Repo) ListPatronLoans(ctx context.Context, patronID string) (*lendingqueriesv1.LoanList, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, damaged, overdue_days
		FROM lending.patron_loans WHERE patron_id = $1 ORDER BY checked_out_at DESC
	`, patronID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := &lendingqueriesv1.LoanList{}
	for rows.Next() {
		var (
			v            lendingqueriesv1.LoanView
			checkedOutAt time.Time
			dueAt        time.Time
			returnedAt   *time.Time
		)
		if err := rows.Scan(&v.LoanId, &v.PatronId, &v.CopyId, &v.Status, &checkedOutAt, &dueAt, &returnedAt, &v.Damaged, &v.OverdueDays); err != nil {
			return nil, err
		}
		v.CheckedOutAt = timestamppb.New(checkedOutAt)
		v.DueAt = timestamppb.New(dueAt)
		if returnedAt != nil {
			v.ReturnedAt = timestamppb.New(*returnedAt)
		}
		list.Loans = append(list.Loans, &v)
	}
	return list, rows.Err()
}
