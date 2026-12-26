package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// ComplianceReviewsProjection is an async consumer.TxProjection populating ledger.compliance_reviews.
type ComplianceReviewsProjection struct{}

func NewComplianceReviewsProjection() *ComplianceReviewsProjection {
	return &ComplianceReviewsProjection{}
}

func (p *ComplianceReviewsProjection) Name() string {
	return "ledger.compliance_reviews"
}

func (p *ComplianceReviewsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := persistence.FromESEvent(pe)
	if err != nil {
		return fmt.Errorf("compliance_reviews decode %s: %w", pe.EventType, err)
	}

	switch ev := decoded.(type) {
	case eventsv1.ComplianceReviewRequested:
		_, err := tx.Exec(ctx, `
			INSERT INTO ledger.compliance_reviews (
				entry_id, transfer_id, amount_minor, currency, settlement_rail,
				settlement_batch_id, status, version, requested_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,'pending',$7,$8,$8)
			ON CONFLICT (entry_id) DO NOTHING
		`,
			ev.EntryID.String(), ev.TransferID.String(), ev.AmountMinor, ev.Currency,
			ev.SettlementRail, ev.SettlementBatchID, pe.StreamVersion, ev.RequestedAt.UTC(),
		)
		return err

	case eventsv1.ComplianceReviewCompleted:
		_, err := tx.Exec(ctx, `
			UPDATE ledger.compliance_reviews
			SET status = $2, decision_notes = $3, completed_at = $4, updated_at = $4, version = $5
			WHERE entry_id = $1 AND version < $5
		`, ev.EntryID.String(), ev.Decision, ev.Notes, ev.CompletedAt.UTC(), pe.StreamVersion)
		return err

	default:
		return nil
	}
}
