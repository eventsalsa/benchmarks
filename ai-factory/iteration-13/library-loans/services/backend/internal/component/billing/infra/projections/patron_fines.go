// Package projections implements inline read-model updaters for billing.
package projections

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/component/billing/domain"
)

// PatronFinesProjector maintains billing.patron_fines inline inside write transactions.
type PatronFinesProjector struct{}

// UpsertFine writes or updates a fine row in billing.patron_fines.
func (PatronFinesProjector) UpsertFine(ctx context.Context, tx pgx.Tx, f domain.Fine, version int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO billing.patron_fines (
			fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents,
			currency, status, waiver_reason, assessed_at, settled_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (fine_id) DO UPDATE SET
			status        = EXCLUDED.status,
			waiver_reason = EXCLUDED.waiver_reason,
			settled_at    = EXCLUDED.settled_at,
			version       = EXCLUDED.version
	`, f.FineID, f.LoanID, f.PatronID, f.CopyID, f.OverdueDays, f.AmountCents,
		f.Currency, f.Status, f.WaiverReason, f.AssessedAt, f.SettledAt, version)
	return err
}
