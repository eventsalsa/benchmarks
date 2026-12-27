// Package projections implements inline read-model projections for transfers.
package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/shared/money"
)

// TransferSummariesProjection maintains transfers.transfer_summaries inline
// inside the write transaction.
type TransferSummariesProjection struct {
	codec *persistence.EventCodec
}

var _ cqrspostgres.Projection = (*TransferSummariesProjection)(nil)

// NewTransferSummariesProjection creates a TransferSummariesProjection using
// the BC's EventCodec so encrypted fields are decoded and upcast safely.
func NewTransferSummariesProjection(codec *persistence.EventCodec) (*TransferSummariesProjection, error) {
	if codec == nil {
		return nil, fmt.Errorf("transfer_summaries projection: codec must not be nil")
	}
	return &TransferSummariesProjection{codec: codec}, nil
}

// Name returns the projection name.
func (*TransferSummariesProjection) Name() string { return "transfer_summaries" }

// Handle applies a single persisted event to transfers.transfer_summaries idempotently.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection signature
func (p *TransferSummariesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode event %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}

	switch ev := decoded[0].(type) {
	case eventsv2.TransferCreated:
		status := "pending"
		if ev.RequiresApproval {
			status = "pending_approval"
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO transfers.transfer_summaries (
				transfer_id, source_account_id, destination_account_id,
				beneficiary_name, beneficiary_account_last4, beneficiary_routing_last4,
				amount_minor, currency, reference, idempotency_key,
				status, requires_approval, created_by, version, created_at, updated_at
			) VALUES (
				$1, $2, $3,
				$4, $5, $6,
				$7, $8, $9, $10,
				$11, $12, $13, $14, $15, $15
			)
			ON CONFLICT (transfer_id) DO UPDATE SET
				source_account_id = EXCLUDED.source_account_id,
				destination_account_id = EXCLUDED.destination_account_id,
				beneficiary_name = EXCLUDED.beneficiary_name,
				beneficiary_account_last4 = EXCLUDED.beneficiary_account_last4,
				beneficiary_routing_last4 = EXCLUDED.beneficiary_routing_last4,
				amount_minor = EXCLUDED.amount_minor,
				currency = EXCLUDED.currency,
				reference = EXCLUDED.reference,
				idempotency_key = EXCLUDED.idempotency_key,
				status = EXCLUDED.status,
				requires_approval = EXCLUDED.requires_approval,
				created_by = EXCLUDED.created_by,
				version = EXCLUDED.version,
				created_at = EXCLUDED.created_at,
				updated_at = EXCLUDED.updated_at
			WHERE transfers.transfer_summaries.version < EXCLUDED.version
		`,
			ev.TransferID, ev.SourceAccountID, ev.DestinationAccountID,
			ev.BeneficiaryName, money.MaskLast4(ev.BeneficiaryAccountNumber), money.MaskLast4(ev.BeneficiaryRoutingNumber),
			ev.AmountMinor, ev.Currency, ev.Reference, ev.IdempotencyKey,
			status, ev.RequiresApproval, ev.CreatedBy, pe.StreamVersion, ev.CreatedAt,
		)
	case eventsv1.TransferApproved:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = 'pending',
			    approved_by = $2,
			    approval_reason = $3,
			    approved_at = $4,
			    version = $5,
			    updated_at = $4
			WHERE transfer_id = $1 AND version < $5
		`, ev.TransferID, ev.ApprovedBy, ev.Reason, ev.ApprovedAt, pe.StreamVersion)
	case eventsv1.TransferRejected:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = 'rejected',
			    rejected_by = $2,
			    rejection_reason = $3,
			    rejected_at = $4,
			    version = $5,
			    updated_at = $4
			WHERE transfer_id = $1 AND version < $5
		`, ev.TransferID, ev.RejectedBy, ev.Reason, ev.RejectedAt, pe.StreamVersion)
	case eventsv1.TransferSubmitted:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = 'submitted',
			    provider_ref = $2,
			    version = $3,
			    updated_at = $4
			WHERE transfer_id = $1 AND version < $3
		`, ev.TransferID, ev.ProviderRef, pe.StreamVersion, ev.SubmittedAt)
	case eventsv1.TransferSettled:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = 'settled',
			    provider_ref = $2,
			    version = $3,
			    updated_at = $4
			WHERE transfer_id = $1 AND version < $3
		`, ev.TransferID, ev.ProviderRef, pe.StreamVersion, ev.SettledAt)
	case eventsv1.TransferReversed:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = 'reversed',
			    reversed_by = $2,
			    reversal_reason = $3,
			    reversed_at = $4,
			    version = $5,
			    updated_at = $4
			WHERE transfer_id = $1 AND version < $5
		`, ev.TransferID, ev.ReversedBy, ev.Reason, ev.ReversedAt, pe.StreamVersion)
	case eventsv1.TransferFailed:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = 'failed',
			    failure_reason = $2,
			    version = $3,
			    updated_at = $4
			WHERE transfer_id = $1 AND version < $3
		`, ev.TransferID, ev.Reason, pe.StreamVersion, ev.FailedAt)
	case eventsv1.TransferCancelled:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = 'cancelled',
			    cancel_reason = $2,
			    version = $3,
			    updated_at = $4
			WHERE transfer_id = $1 AND version < $3
		`, ev.TransferID, ev.Reason, pe.StreamVersion, ev.CancelledAt)
	}
	return err
}
