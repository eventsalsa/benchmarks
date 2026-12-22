package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// PatronLateFeeSummaryProjection maintains the inline patron_late_fee_summaries read model.
type PatronLateFeeSummaryProjection struct{}

// NewPatronLateFeeSummaryProjection creates the patron late fee summary projection effect.
func NewPatronLateFeeSummaryProjection() *PatronLateFeeSummaryProjection {
	return &PatronLateFeeSummaryProjection{}
}

// ApplyLateFeeEvent increments the patron summary for a LateFeeAssessed event.
func (p *PatronLateFeeSummaryProjection) ApplyLateFeeEvent(ctx context.Context, tx pgx.Tx, _ string, event domain.LateFeeEvent) error {
	ev, ok := event.(v1.LateFeeAssessed)
	if !ok {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO patron_late_fee_summaries (
			patron_id, fee_count, total_amount_cents, last_assessed_at
		) VALUES (
			$1::uuid, 1, $2, $3::timestamptz
		)
		ON CONFLICT (patron_id) DO UPDATE SET
			fee_count = patron_late_fee_summaries.fee_count + 1,
			total_amount_cents = patron_late_fee_summaries.total_amount_cents + EXCLUDED.total_amount_cents,
			last_assessed_at = GREATEST(patron_late_fee_summaries.last_assessed_at, EXCLUDED.last_assessed_at)`,
		ev.PatronID, ev.AmountCents, ev.AssessedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("update patron late fee summary %s: %w", ev.PatronID, err)
	}
	return nil
}
