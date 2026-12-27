package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// NewAdapter builds the transactional State-Based persistence adapter for immutable AuditRecord.
func NewAdapter(rwDB schemaiso.TxBeginner) persistence.Adapter[domain.AuditRecord, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.AuditRecord) ([]any, error)) error {
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var cur domain.AuditRecord
			err := tx.QueryRow(txCtx, `
				SELECT record_id, action, loan_id, patron_id, copy_id, damaged, overdue_days, occurred_at
				FROM audit.audit_records
				WHERE record_id = $1
			`, id).Scan(&cur.ID, &cur.Action, &cur.LoanID, &cur.PatronID, &cur.CopyID, &cur.Damaged, &cur.OverdueDays, &cur.OccurredAt)
			if errors.Is(err, pgx.ErrNoRows) {
				cur = domain.InitialAuditRecord(id)
			} else if err != nil {
				return err
			}
			emitted, err := decide(cur)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := cur
			for _, ev := range emitted {
				next = domain.EvolveAuditRecord(next, ev)
			}
			_, err = tx.Exec(txCtx, `
				INSERT INTO audit.audit_records (
					record_id, action, loan_id, patron_id, copy_id, damaged, overdue_days, occurred_at, version
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1)
				ON CONFLICT DO NOTHING
			`, next.ID, next.Action, next.LoanID, next.PatronID, next.CopyID, next.Damaged, next.OverdueDays, next.OccurredAt)
			return err
		})
	})
}

// AuditRecordRow represents a read-model row from audit.audit_records.
type AuditRecordRow struct {
	RecordID    string
	Action      string
	LoanID      string
	PatronID    string
	CopyID      string
	Damaged     bool
	OverdueDays int64
	OccurredAt  time.Time
}
