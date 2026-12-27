// Package persistence implements state-based PostgreSQL storage for billing.
package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/billing/domain"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// FineInlineProjector updates billing.patron_fines inside the write transaction.
type FineInlineProjector interface {
	UpsertFine(ctx context.Context, tx pgx.Tx, f domain.Fine, version int64) error
}

// NewFineAdapter builds a transactional State-Based persistence.Adapter for Fine.
func NewFineAdapter(db schemaiso.TxBeginner, inline FineInlineProjector) persistence.Adapter[domain.Fine, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Fine) ([]any, error)) error {
		return schemaiso.InTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadFineTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialFine(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := state
			for _, ev := range emitted {
				next = domain.EvolveFine(next, ev)
			}
			nextVer := ver + 1
			inserted, err := saveFineTx(txCtx, tx, next, ver, nextVer)
			if err != nil || !inserted {
				return err
			}
			if inline != nil {
				return inline.UpsertFine(txCtx, tx, next, nextVer)
			}
			return nil
		})
	})
}

func loadFineTx(ctx context.Context, tx pgx.Tx, id string) (domain.Fine, int64, error) {
	var f domain.Fine
	var ver int64
	err := tx.QueryRow(ctx, `
		SELECT fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents, currency,
		       status, waiver_reason, assessed_at, settled_at, version
		FROM billing.fines
		WHERE fine_id = $1
		FOR UPDATE
	`, id).Scan(
		&f.FineID, &f.LoanID, &f.PatronID, &f.CopyID, &f.OverdueDays, &f.AmountCents,
		&f.Currency, &f.Status, &f.WaiverReason, &f.AssessedAt, &f.SettledAt, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Fine{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Fine{}, 0, err
	}
	f.Exists = true
	return f, ver, nil
}

func saveFineTx(ctx context.Context, tx pgx.Tx, f domain.Fine, expectedVer, nextVer int64) (bool, error) {
	if expectedVer == 0 {
		tag, err := tx.Exec(ctx, `
			INSERT INTO billing.fines (
				fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents,
				currency, status, waiver_reason, assessed_at, settled_at, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (loan_id) DO NOTHING
		`, f.FineID, f.LoanID, f.PatronID, f.CopyID, f.OverdueDays, f.AmountCents,
			f.Currency, f.Status, f.WaiverReason, f.AssessedAt, f.SettledAt, nextVer)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return false, persistence.ErrConcurrencyConflict
			}
			return false, err
		}
		// Duplicate loan_id is an idempotent no-op.
		return tag.RowsAffected() > 0, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE billing.fines
		SET status = $2, waiver_reason = $3, settled_at = $4, version = $5
		WHERE fine_id = $1 AND version = $6
	`, f.FineID, f.Status, f.WaiverReason, f.SettledAt, nextVer, expectedVer)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, persistence.ErrConcurrencyConflict
	}
	return true, nil
}
