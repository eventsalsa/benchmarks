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

type LateFeeRepository struct {
	pool   *pgxpool.Pool
	outbox OutboxWriter
}

func NewLateFeeRepository(pool *pgxpool.Pool, outbox OutboxWriter) *LateFeeRepository {
	return &LateFeeRepository{pool: pool, outbox: outbox}
}

func (r *LateFeeRepository) Adapter() persistence.Adapter[domain.LateFeeState, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(state domain.LateFeeState) ([]any, error)) error {
		return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
			state, err := r.loadTx(ctx, tx, id)
			if err != nil && !errors.Is(err, persistence.ErrNotFound) {
				return err
			}
			if errors.Is(err, persistence.ErrNotFound) {
				state = domain.InitialLateFee(id)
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
				next = domain.EvolveLateFee(next, ev)
			}
			inserted, err := r.saveTx(ctx, tx, expectedVersion, next)
			if err != nil {
				return err
			}
			if inserted && r.outbox != nil {
				for _, ev := range events {
					if e, ok := ev.(eventsv1.LateFeeAssessed); ok {
						if err := r.outbox.Write(ctx, tx, pubevents.TopicLateFeeAssessedV1, e, "LateFeeAssessed.v1", string(messaging.ScopeInternal), pubevents.BoundedContext); err != nil {
							return fmt.Errorf("write LateFeeAssessed outbox: %w", err)
						}
					}
				}
			}
			return nil
		})
	})
}

func (r *LateFeeRepository) loadTx(ctx context.Context, tx pgx.Tx, id string) (domain.LateFeeState, error) {
	var (
		state  domain.LateFeeState
		status string
		paidAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT late_fee_id, loan_id, patron_id, overdue_days, amount_cents,
		       status, assessed_at, paid_at, version
		FROM late_fees
		WHERE late_fee_id = $1
		FOR UPDATE`, id).Scan(
		&state.ID, &state.LoanID, &state.PatronID, &state.OverdueDays,
		&state.AmountCents, &status, &state.AssessedAt, &paidAt, &state.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.LateFeeState{}, persistence.ErrNotFound
		}
		return domain.LateFeeState{}, fmt.Errorf("load late fee %s: %w", id, err)
	}
	state.Status = domain.LateFeeStatus(status)
	state.PaidAt = paidAt
	return state, nil
}

func (r *LateFeeRepository) saveTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, state domain.LateFeeState) (bool, error) {
	if expectedVersion == 0 {
		tag, err := tx.Exec(ctx, `
			INSERT INTO late_fees (
				late_fee_id, loan_id, patron_id, overdue_days, amount_cents,
				status, assessed_at, paid_at, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (loan_id) DO NOTHING`,
			state.ID, state.LoanID, state.PatronID, state.OverdueDays,
			state.AmountCents, string(state.Status), state.AssessedAt, state.PaidAt, state.Version,
		)
		if err != nil {
			return false, fmt.Errorf("insert late fee: %w", err)
		}
		return tag.RowsAffected() > 0, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE late_fees
		SET status = $2,
		    paid_at = $3,
		    version = $4
		WHERE late_fee_id = $1 AND version = $5`,
		state.ID, string(state.Status), state.PaidAt, state.Version, expectedVersion,
	)
	if err != nil {
		return false, fmt.Errorf("update late fee: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, persistence.ErrConcurrencyConflict
	}
	return false, nil
}
