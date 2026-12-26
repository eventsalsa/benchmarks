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

type AuditEntryRepository struct {
	pool *pgxpool.Pool
}

func NewAuditEntryRepository(pool *pgxpool.Pool) *AuditEntryRepository {
	return &AuditEntryRepository{pool: pool}
}

func (r *AuditEntryRepository) Adapter() persistence.Adapter[domain.AuditEntryState, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(state domain.AuditEntryState) ([]any, error)) error {
		return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
			state, err := r.loadTx(ctx, tx, id)
			if err != nil && !errors.Is(err, persistence.ErrNotFound) {
				return err
			}
			if errors.Is(err, persistence.ErrNotFound) {
				state = domain.InitialAuditEntry(id)
			}
			events, err := decide(state)
			if err != nil {
				return err
			}
			if len(events) == 0 {
				return nil
			}
			next := state
			for _, ev := range events {
				next = domain.EvolveAuditEntry(next, ev)
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO audit_entries (
					audit_id, loan_id, copy_id, patron_id, condition,
					overdue_days, recorded_at, version
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
				ON CONFLICT (loan_id) DO NOTHING`,
				next.ID, next.LoanID, next.CopyID, next.PatronID,
				next.Condition, next.OverdueDays, next.RecordedAt, next.Version,
			)
			if err != nil {
				return fmt.Errorf("insert audit entry: %w", err)
			}
			return nil
		})
	})
}

func (r *AuditEntryRepository) loadTx(ctx context.Context, tx pgx.Tx, id string) (domain.AuditEntryState, error) {
	var state domain.AuditEntryState
	err := tx.QueryRow(ctx, `
		SELECT audit_id, loan_id, copy_id, patron_id, condition,
		       overdue_days, recorded_at, version
		FROM audit_entries
		WHERE audit_id = $1`, id).Scan(
		&state.ID, &state.LoanID, &state.CopyID, &state.PatronID,
		&state.Condition, &state.OverdueDays, &state.RecordedAt, &state.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AuditEntryState{}, persistence.ErrNotFound
		}
		return domain.AuditEntryState{}, fmt.Errorf("load audit entry %s: %w", id, err)
	}
	state.Exists = true
	return state, nil
}
