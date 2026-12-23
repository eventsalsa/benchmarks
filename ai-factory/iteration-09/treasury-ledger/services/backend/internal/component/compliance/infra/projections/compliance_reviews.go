package projections

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"example.com/treasury-ledger/internal/component/compliance/domain"
	eventsv1 "example.com/treasury-ledger/internal/component/compliance/domain/events/v1"
	"example.com/treasury-ledger/internal/component/compliance/infra/persistence"
)

// ComplianceReviews maintains the inline compliance review read model.
type ComplianceReviews struct {
	codec *persistence.EventCodec
}

// NewComplianceReviews creates the inline compliance review projection.
func NewComplianceReviews(codec *persistence.EventCodec) *ComplianceReviews {
	return &ComplianceReviews{codec: codec}
}

// Handle implements cqrspostgres.Projection.
func (p *ComplianceReviews) Handle(ctx context.Context, tx pgx.Tx, persisted store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{persisted})
	if err != nil {
		return err
	}
	if len(decoded) != 1 {
		return fmt.Errorf("compliance review projection expected one event, got %d", len(decoded))
	}
	switch e := decoded[0].(type) {
	case eventsv1.ComplianceReviewRequested:
		_, err := tx.Exec(ctx, `
			INSERT INTO compliance.compliance_reviews (
				transfer_id, customer_id, amount_minor, currency, threshold_minor, status,
				settled_at, requested_at, stream_version, created_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$8,$8)
			ON CONFLICT (transfer_id) DO NOTHING
		`, e.TransferID, e.CustomerID, e.AmountMinor, e.Currency, e.ThresholdMinor, string(domain.StatusPending),
			e.SettledAt, e.RequestedAt, persisted.StreamVersion)
		return err
	case eventsv1.ComplianceReviewApproved:
		return p.applyDecision(ctx, tx, persisted, e.TransferID, domain.StatusApproved, e.ReviewerID, e.Reason, e.DecidedAt)
	case eventsv1.ComplianceReviewRejected:
		return p.applyDecision(ctx, tx, persisted, e.TransferID, domain.StatusRejected, e.ReviewerID, e.Reason, e.DecidedAt)
	default:
		return nil
	}
}

func (p *ComplianceReviews) applyDecision(ctx context.Context, tx pgx.Tx, persisted store.PersistedEvent, transferID string, status domain.Status, reviewerID, reason string, decidedAt time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE compliance.compliance_reviews
		SET status = $2, reason = $3, reviewer_id = $4, decided_at = $5,
		    stream_version = $6, updated_at = $5
		WHERE transfer_id = $1 AND stream_version < $6
	`, transferID, string(status), reason, reviewerID, decidedAt, persisted.StreamVersion)
	return err
}
