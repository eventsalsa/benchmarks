// Package projections implements inline read-model updaters for audit.
package projections

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
)

// ReturnAuditLogProjector maintains audit.return_audit_log inline inside write transactions.
type ReturnAuditLogProjector struct{}

// InsertEntry appends an immutable audit log entry.
func (ReturnAuditLogProjector) InsertEntry(ctx context.Context, tx pgx.Tx, a domain.AuditEntry, version int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO audit.return_audit_log (
			audit_id, loan_id, patron_id, copy_id, condition, overdue_days,
			returned_at, due_at, recorded_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (audit_id) DO NOTHING
	`, a.AuditID, a.LoanID, a.PatronID, a.CopyID, a.Condition,
		a.OverdueDays, a.ReturnedAt, a.DueAt, a.RecordedAt, version)
	return err
}
