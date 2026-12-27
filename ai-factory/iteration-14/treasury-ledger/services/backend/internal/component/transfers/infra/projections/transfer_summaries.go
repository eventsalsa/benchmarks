package projections

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// TransferSummariesProjection updates transfers.transfer_summaries inline inside the write transaction.
// It uses redacted event decoding (with v1->v2 upcasting) so no KMS/DEK access is required and never stores bank numbers.
type TransferSummariesProjection struct {
	codec *persistence.TransferEventCodec
}

var _ cqrspostgres.Projection = (*TransferSummariesProjection)(nil)

// NewTransferSummariesProjection constructs a TransferSummariesProjection.
func NewTransferSummariesProjection(codec *persistence.TransferEventCodec) (*TransferSummariesProjection, error) {
	if codec == nil {
		return nil, errors.New("transfers projections: codec must not be nil")
	}
	return &TransferSummariesProjection{codec: codec}, nil
}

// Handle applies one persisted event idempotently to transfers.transfer_summaries.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection interface.
func (p *TransferSummariesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	ev, err := p.codec.DecodeRedacted(ctx, pe)
	if err != nil {
		return fmt.Errorf("decode redacted transfer event %s: %w", pe.EventType, err)
	}

	switch e := ev.(type) {
	case eventsv2.TransferInitiated:
		status := domain.StatusPendingSettlement
		if e.RequiresApproval {
			status = domain.StatusPendingApproval
		}
		// Do not suppress unique violation on idempotency_key: it enforces Rule 3 atomically.
		_, err = tx.Exec(ctx, `
			INSERT INTO transfers.transfer_summaries (
				transfer_id, source_account_id, destination_account_id, destination_account_last4,
				amount_minor, currency, idempotency_key, status,
				initiated_by, requires_approval, bank_details_erased, version, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4,
				$5, $6, $7, $8,
				$9, $10, FALSE, $11, $12, $12
			)
		`, e.TransferID, e.SourceAccountID, e.DestinationAccountID, e.DestinationAccountLast4,
			e.AmountMinor, e.Currency, e.IdempotencyKey, status,
			e.InitiatedBy, e.RequiresApproval, pe.StreamVersion, e.InitiatedAt.UTC())
		return err

	case eventsv1.TransferApproved:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, approved_by = $3, approval_reason = $4, approved_at = $5,
			    version = $6, updated_at = $5
			WHERE transfer_id = $1 AND version < $6
		`, e.TransferID, domain.StatusPendingSettlement, e.ApprovedBy, e.Reason, e.ApprovedAt.UTC(), pe.StreamVersion)
		return err

	case eventsv1.TransferRejected:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, rejected_by = $3, rejection_reason = $4, rejected_at = $5,
			    version = $6, updated_at = $5
			WHERE transfer_id = $1 AND version < $6
		`, e.TransferID, domain.StatusRejected, e.RejectedBy, e.Reason, e.RejectedAt.UTC(), pe.StreamVersion)
		return err

	case eventsv1.TransferSettled:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, provider_ref = $3, version = $4, updated_at = $5
			WHERE transfer_id = $1 AND version < $4
		`, e.TransferID, domain.StatusSettled, e.ProviderRef, pe.StreamVersion, e.SettledAt.UTC())
		return err

	case eventsv1.TransferFailed:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, provider_ref = $3, failure_reason_code = $4, version = $5, updated_at = $6
			WHERE transfer_id = $1 AND version < $5
		`, e.TransferID, domain.StatusFailed, e.ProviderRef, e.ReasonCode, pe.StreamVersion, e.FailedAt.UTC())
		return err

	case eventsv1.TransferCancelled:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, version = $3, updated_at = $4
			WHERE transfer_id = $1 AND version < $3
		`, e.TransferID, domain.StatusCancelled, pe.StreamVersion, e.CancelledAt.UTC())
		return err

	case eventsv1.TransferPostingConfirmed:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, journal_entry_id = $3, version = $4, updated_at = $5
			WHERE transfer_id = $1 AND version < $4
		`, e.TransferID, domain.StatusCompleted, e.JournalEntryID, pe.StreamVersion, e.ConfirmedAt.UTC())
		return err

	case eventsv1.TransferReversed:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, reversed_by = $3, reversal_reason = $4, reversed_at = $5,
			    version = $6, updated_at = $5
			WHERE transfer_id = $1 AND version < $6
		`, e.TransferID, domain.StatusReversalPending, e.ReversedBy, e.Reason, e.ReversedAt.UTC(), pe.StreamVersion)
		return err

	case eventsv1.TransferReversalConfirmed:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, reversal_journal_entry_id = $3, version = $4, updated_at = $5
			WHERE transfer_id = $1 AND version < $4
		`, e.TransferID, domain.StatusReversed, e.ReversalJournalEntryID, pe.StreamVersion, e.ConfirmedAt.UTC())
		return err

	case eventsv1.TransferBankDetailsErased:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET bank_details_erased = TRUE, version = $2, updated_at = $3
			WHERE transfer_id = $1 AND version < $2
		`, e.TransferID, pe.StreamVersion, e.ErasedAt.UTC())
		return err

	default:
		return nil
	}
}
