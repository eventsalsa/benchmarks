package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"example.com/treasury-ledger/internal/component/transfers/domain"
	eventsv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
	"example.com/treasury-ledger/internal/component/transfers/infra/persistence"
)

// TransferSummaries maintains the inline transfer read model.
type TransferSummaries struct {
	codec *persistence.EventCodec
}

// NewTransferSummaries creates the inline transfer summary projection.
func NewTransferSummaries(codec *persistence.EventCodec) *TransferSummaries {
	return &TransferSummaries{codec: codec}
}

// Handle implements cqrspostgres.Projection.
func (p *TransferSummaries) Handle(ctx context.Context, tx pgx.Tx, persisted store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, tx, []store.PersistedEvent{persisted})
	if err != nil {
		return err
	}
	if len(decoded) != 1 {
		return fmt.Errorf("transfer projection expected one event, got %d", len(decoded))
	}
	switch e := decoded[0].(type) {
	case eventsv1.TransferCreated:
		return p.applyCreated(ctx, tx, persisted, e)
	case eventsv1.TransferProcessing:
		_, err := tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, provider_reference = $3, updated_at = $4, stream_version = $5
			WHERE transfer_id = $1 AND stream_version < $5
		`, e.TransferID, string(domain.StatusProcessing), e.ProviderReference, e.OccurredAt, persisted.StreamVersion)
		return err
	case eventsv1.TransferSettled:
		_, err := tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, provider_reference = $3, settled_at = $4, updated_at = $4, stream_version = $5
			WHERE transfer_id = $1 AND stream_version < $5
		`, e.TransferID, string(domain.StatusSettled), e.ProviderReference, e.SettledAt, persisted.StreamVersion)
		return err
	case eventsv1.TransferFailed:
		_, err := tx.Exec(ctx, `
			UPDATE transfers.transfer_summaries
			SET status = $2, provider_reference = $3, failure_code = $4, failed_at = $5, updated_at = $5, stream_version = $6
			WHERE transfer_id = $1 AND stream_version < $6
		`, e.TransferID, string(domain.StatusFailed), e.ProviderReference, e.FailureCode, e.FailedAt, persisted.StreamVersion)
		return err
	default:
		return nil
	}
}

func (p *TransferSummaries) applyCreated(ctx context.Context, tx pgx.Tx, persisted store.PersistedEvent, e eventsv1.TransferCreated) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO transfers.transfer_summaries (
			transfer_id, customer_id, status, amount_minor, currency,
			source_account_last4, destination_account_last4,
			created_at, updated_at, stream_version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (transfer_id) DO UPDATE SET
			customer_id = EXCLUDED.customer_id,
			status = EXCLUDED.status,
			amount_minor = EXCLUDED.amount_minor,
			currency = EXCLUDED.currency,
			source_account_last4 = EXCLUDED.source_account_last4,
			destination_account_last4 = EXCLUDED.destination_account_last4,
			created_at = EXCLUDED.created_at,
			updated_at = EXCLUDED.updated_at,
			stream_version = EXCLUDED.stream_version
		WHERE transfers.transfer_summaries.stream_version < EXCLUDED.stream_version
	`, e.TransferID, e.CustomerID, string(domain.StatusPending), e.AmountMinor, e.Currency,
		last4(e.SourceAccountNumber), last4(e.DestinationAccountNumber), e.CreatedAt, e.CreatedAt, persisted.StreamVersion)
	return err
}

func last4(value string) string {
	runes := []rune(value)
	if len(runes) <= 4 {
		return value
	}
	return string(runes[len(runes)-4:])
}
