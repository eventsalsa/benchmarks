package persistence

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/persistence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"library-loans/internal/lending/domain"
)

type CopyRepository struct {
	pool *pgxpool.Pool
}

func NewCopyRepository(pool *pgxpool.Pool) *CopyRepository {
	return &CopyRepository{pool: pool}
}

func (r *CopyRepository) Adapter() persistence.Adapter[domain.CopyState, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(state domain.CopyState) ([]any, error)) error {
		return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
			state, err := r.loadTx(ctx, tx, id)
			if err != nil && !errors.Is(err, persistence.ErrNotFound) {
				return err
			}
			if errors.Is(err, persistence.ErrNotFound) {
				state = domain.InitialCopy(id)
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
				next = domain.EvolveCopy(next, ev)
			}
			return r.saveTx(ctx, tx, expectedVersion, next)
		})
	})
}

func (r *CopyRepository) loadTx(ctx context.Context, tx pgx.Tx, id string) (domain.CopyState, error) {
	var (
		state  domain.CopyState
		status string
	)
	err := tx.QueryRow(ctx, `
		SELECT copy_id, isbn, title, author, status, active_loan_id,
		       quarantine_reason, registered_at, updated_at, version
		FROM copies
		WHERE copy_id = $1
		FOR UPDATE`, id).Scan(
		&state.ID, &state.ISBN, &state.Title, &state.Author, &status,
		&state.ActiveLoanID, &state.QuarantineReason,
		&state.RegisteredAt, &state.UpdatedAt, &state.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.CopyState{}, persistence.ErrNotFound
		}
		return domain.CopyState{}, fmt.Errorf("load copy %s: %w", id, err)
	}
	state.Status = domain.CopyStatus(status)
	return state, nil
}

func (r *CopyRepository) saveTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, state domain.CopyState) error {
	if expectedVersion == 0 {
		_, err := tx.Exec(ctx, `
			INSERT INTO copies (
				copy_id, isbn, title, author, status, active_loan_id,
				quarantine_reason, registered_at, updated_at, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			state.ID, state.ISBN, state.Title, state.Author, string(state.Status),
			state.ActiveLoanID, state.QuarantineReason,
			state.RegisteredAt, state.UpdatedAt, state.Version,
		)
		if err != nil {
			if pgErrorCode(err) == pgUniqueViolation {
				return persistence.ErrConcurrencyConflict
			}
			return fmt.Errorf("insert copy: %w", err)
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE copies
		SET status = $2,
		    active_loan_id = $3,
		    quarantine_reason = $4,
		    updated_at = $5,
		    version = $6
		WHERE copy_id = $1 AND version = $7`,
		state.ID, string(state.Status), state.ActiveLoanID, state.QuarantineReason,
		state.UpdatedAt, state.Version, expectedVersion,
	)
	if err != nil {
		return fmt.Errorf("update copy: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}
