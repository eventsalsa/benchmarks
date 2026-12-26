package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/persistence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
	pubevents "library-loans/internal/lending/public/events"
)

type LoanRepository struct {
	pool   *pgxpool.Pool
	outbox OutboxWriter
}

func NewLoanRepository(pool *pgxpool.Pool, outbox OutboxWriter) *LoanRepository {
	return &LoanRepository{pool: pool, outbox: outbox}
}

func (r *LoanRepository) Adapter() persistence.Adapter[domain.LoanState, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(state domain.LoanState) ([]any, error)) error {
		return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
			state, err := r.loadTx(ctx, tx, id)
			if err != nil && !errors.Is(err, persistence.ErrNotFound) {
				return err
			}
			if errors.Is(err, persistence.ErrNotFound) {
				state = domain.InitialLoan(id)
			}
			events, err := decide(state)
			if err != nil {
				return err
			}
			if len(events) == 0 {
				return nil
			}
			expectedVersion := state.Version
			next := state
			for _, ev := range events {
				next = domain.EvolveLoan(next, ev)
			}

			for _, ev := range events {
				switch e := ev.(type) {
				case eventsv1.LoanOpened:
					if err := r.verifyBorrowPrerequisitesTx(ctx, tx, e.PatronID, e.CopyID); err != nil {
						return err
					}
					if err := r.insertTx(ctx, tx, next); err != nil {
						return err
					}
					if r.outbox != nil {
						if err := r.outbox.Write(ctx, tx, pubevents.TopicLoanOpenedV1, e, "LoanOpened.v1", string(messaging.ScopeInternal), pubevents.BoundedContext); err != nil {
							return fmt.Errorf("write LoanOpened outbox: %w", err)
						}
					}
				case eventsv1.LoanReturned:
					if err := r.updateReturnedTx(ctx, tx, expectedVersion, next); err != nil {
						return err
					}
					if r.outbox != nil {
						if err := r.outbox.Write(ctx, tx, pubevents.TopicLoanReturnedV1, e, "LoanReturned.v1", string(messaging.ScopeInternal), pubevents.BoundedContext); err != nil {
							return fmt.Errorf("write LoanReturned outbox: %w", err)
						}
						contract := pubevents.LoanReturnedV1{
							LoanID:      e.LoanID,
							CopyID:      e.CopyID,
							PatronID:    e.PatronID,
							DueAt:       e.DueAt,
							ReturnedAt:  e.ReturnedAt,
							Condition:   e.Condition,
							OverdueDays: e.OverdueDays,
						}
						if err := r.outbox.Write(ctx, tx, pubevents.TopicContractLoanReturned, contract, pubevents.TopicContractLoanReturned, string(messaging.ScopeContract), pubevents.BoundedContext); err != nil {
							return fmt.Errorf("write LoanReturned contract outbox: %w", err)
						}
					}
				}
			}
			return nil
		})
	})
}

func (r *LoanRepository) verifyBorrowPrerequisitesTx(ctx context.Context, tx pgx.Tx, patronID, copyID string) error {
	var patronStatus string
	err := tx.QueryRow(ctx, `SELECT status FROM patrons WHERE patron_id = $1 FOR SHARE`, patronID).Scan(&patronStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPatronNotFound
		}
		return fmt.Errorf("check patron %s: %w", patronID, err)
	}
	if patronStatus == string(domain.PatronStatusErased) {
		return domain.ErrPatronErased
	}
	if patronStatus == string(domain.PatronStatusSuspended) {
		return domain.ErrPatronSuspended
	}

	var copyStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM copies WHERE copy_id = $1 FOR SHARE`, copyID).Scan(&copyStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrCopyNotFound
		}
		return fmt.Errorf("check copy %s: %w", copyID, err)
	}
	if copyStatus != string(domain.CopyStatusAvailable) {
		return domain.ErrCopyNotAvailable
	}
	return nil
}

func (r *LoanRepository) loadTx(ctx context.Context, tx pgx.Tx, id string) (domain.LoanState, error) {
	var (
		state      domain.LoanState
		status     string
		returnedAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT loan_id, copy_id, patron_id, status, borrowed_at, due_at,
		       returned_at, condition, overdue_days, version
		FROM loans
		WHERE loan_id = $1
		FOR UPDATE`, id).Scan(
		&state.ID, &state.CopyID, &state.PatronID, &status,
		&state.BorrowedAt, &state.DueAt, &returnedAt,
		&state.Condition, &state.OverdueDays, &state.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.LoanState{}, persistence.ErrNotFound
		}
		return domain.LoanState{}, fmt.Errorf("load loan %s: %w", id, err)
	}
	state.Status = domain.LoanStatus(status)
	state.ReturnedAt = returnedAt
	return state, nil
}

func (r *LoanRepository) insertTx(ctx context.Context, tx pgx.Tx, state domain.LoanState) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO loans (
			loan_id, copy_id, patron_id, status, borrowed_at, due_at,
			returned_at, condition, overdue_days, version
		) VALUES ($1,$2,$3,$4,$5,$6,NULL,'',0,$7)`,
		state.ID, state.CopyID, state.PatronID, string(state.Status),
		state.BorrowedAt, state.DueAt, state.Version,
	)
	if err != nil {
		if pgErrorCode(err) == pgUniqueViolation {
			if pgConstraintName(err) == "idx_loans_active_copy" {
				return domain.ErrCopyNotAvailable
			}
			return persistence.ErrConcurrencyConflict
		}
		return fmt.Errorf("insert loan: %w", err)
	}
	return nil
}

func (r *LoanRepository) updateReturnedTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, state domain.LoanState) error {
	tag, err := tx.Exec(ctx, `
		UPDATE loans
		SET status = $2,
		    returned_at = $3,
		    condition = $4,
		    overdue_days = $5,
		    version = $6
		WHERE loan_id = $1 AND version = $7`,
		state.ID, string(state.Status), state.ReturnedAt,
		state.Condition, state.OverdueDays, state.Version, expectedVersion,
	)
	if err != nil {
		return fmt.Errorf("update loan returned: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}
