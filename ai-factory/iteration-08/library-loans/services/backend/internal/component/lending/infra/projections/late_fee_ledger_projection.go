package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// LateFeeLedgerProjection maintains the inline late_fee_ledger read model.
type LateFeeLedgerProjection struct{}

// NewLateFeeLedgerProjection creates the late fee ledger projection effect.
func NewLateFeeLedgerProjection() *LateFeeLedgerProjection {
	return &LateFeeLedgerProjection{}
}

// ApplyLateFeeEvent upserts the fee row for a LateFeeAssessed event.
func (p *LateFeeLedgerProjection) ApplyLateFeeEvent(ctx context.Context, tx pgx.Tx, _ string, event domain.LateFeeEvent) error {
	ev, ok := event.(v1.LateFeeAssessed)
	if !ok {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO late_fee_ledger (
			fee_id, copy_id, patron_id, return_ref, days_late, amount_cents, assessed_at, updated_at
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7::timestamptz, NOW()
		)
		ON CONFLICT (fee_id) DO UPDATE SET
			copy_id = EXCLUDED.copy_id,
			patron_id = EXCLUDED.patron_id,
			return_ref = EXCLUDED.return_ref,
			days_late = EXCLUDED.days_late,
			amount_cents = EXCLUDED.amount_cents,
			assessed_at = EXCLUDED.assessed_at,
			updated_at = NOW()`,
		ev.FeeID, ev.CopyID, ev.PatronID, ev.ReturnRef, ev.DaysLate, ev.AmountCents, ev.AssessedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("upsert late fee ledger %s: %w", ev.FeeID, err)
	}
	return nil
}
