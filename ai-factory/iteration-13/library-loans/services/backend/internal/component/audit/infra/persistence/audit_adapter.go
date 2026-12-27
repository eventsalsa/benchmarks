// Package persistence implements state-based PostgreSQL storage for audit.
package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// AuditInlineProjector updates audit.return_audit_log inside the write transaction.
type AuditInlineProjector interface {
	InsertEntry(ctx context.Context, tx pgx.Tx, a domain.AuditEntry, version int64) error
}

// NewAuditEntryAdapter builds a transactional State-Based persistence.Adapter for AuditEntry.
func NewAuditEntryAdapter(db schemaiso.TxBeginner, inline AuditInlineProjector) persistence.Adapter[domain.AuditEntry, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.AuditEntry) ([]any, error)) error {
		return schemaiso.InTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadAuditTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialAuditEntry(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := state
			for _, ev := range emitted {
				next = domain.EvolveAuditEntry(next, ev)
			}
			inserted, err := insertAuditTx(txCtx, tx, next, ver+1)
			if err != nil || !inserted {
				return err
			}
			if inline != nil {
				return inline.InsertEntry(txCtx, tx, next, ver+1)
			}
			return nil
		})
	})
}

func loadAuditTx(ctx context.Context, tx pgx.Tx, id string) (domain.AuditEntry, int64, error) {
	var a domain.AuditEntry
	var ver int64
	err := tx.QueryRow(ctx, `
		SELECT audit_id, loan_id, patron_id, copy_id, condition, overdue_days,
		       returned_at, due_at, recorded_at, version
		FROM audit.return_audit_entries
		WHERE audit_id = $1
		FOR UPDATE
	`, id).Scan(
		&a.AuditID, &a.LoanID, &a.PatronID, &a.CopyID, &a.Condition,
		&a.OverdueDays, &a.ReturnedAt, &a.DueAt, &a.RecordedAt, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AuditEntry{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.AuditEntry{}, 0, err
	}
	a.Exists = true
	return a, ver, nil
}

func insertAuditTx(ctx context.Context, tx pgx.Tx, a domain.AuditEntry, ver int64) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO audit.return_audit_entries (
			audit_id, loan_id, patron_id, copy_id, condition, overdue_days,
			returned_at, due_at, recorded_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (loan_id) DO NOTHING
	`, a.AuditID, a.LoanID, a.PatronID, a.CopyID, a.Condition,
		a.OverdueDays, a.ReturnedAt, a.DueAt, a.RecordedAt, ver)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return false, persistence.ErrConcurrencyConflict
		}
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
