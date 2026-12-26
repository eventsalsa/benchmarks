package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// TransferViewsProjection updates transfers.transfer_views inline inside the
// aggregate write transaction. It stores only the masked last-4 account hint.
type TransferViewsProjection struct {
	codec *persistence.EventCodec
}

// NewTransferViewsProjection creates a new inline TransferViewsProjection.
func NewTransferViewsProjection(codec *persistence.EventCodec) *TransferViewsProjection {
	return &TransferViewsProjection{codec: codec}
}

// Name returns the projection name matching specs/transfers/transfers.choreo.
func (p *TransferViewsProjection) Name() string {
	return "transfer_views"
}

// Handle decodes the persisted event and applies an idempotent version-guarded upsert.
func (p *TransferViewsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	dep, closeDeps := p.codec.NewDeps(tx)
	defer closeDeps()

	ev, err := p.codec.Codec().Decode(ctx, dep, pe)
	if err != nil {
		return fmt.Errorf("transfer_views decode %s: %w", pe.EventType, err)
	}

	switch e := ev.(type) {
	case eventsv1.TransferInitiated:
		_, err = tx.Exec(ctx, `
			INSERT INTO transfers.transfer_views (
				transfer_id, source_account_id, destination_account_id,
				amount_cents, currency, account_last4, external_reference,
				status, initiated_at, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,'pending',$8,$9)
			ON CONFLICT (transfer_id) DO UPDATE SET
				status = EXCLUDED.status,
				account_last4 = EXCLUDED.account_last4,
				version = EXCLUDED.version
			WHERE transfers.transfer_views.version < EXCLUDED.version`,
			e.TransferID, e.SourceAccountID, e.DestinationAccountID,
			e.AmountCents, e.Currency, shared.MaskAccountNumber(e.AccountNumber),
			e.ExternalReference, e.InitiatedAt.UTC(), pe.StreamVersion,
		)
	case eventsv1.TransferSettled:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_views
			SET status = 'settled',
			    provider_event_id = $2,
			    settled_at = $3,
			    version = $4
			WHERE transfer_id = $1 AND version < $4`,
			e.TransferID, e.ProviderEventID, e.SettledAt.UTC(), pe.StreamVersion,
		)
	case eventsv1.TransferFailed:
		_, err = tx.Exec(ctx, `
			UPDATE transfers.transfer_views
			SET status = 'failed',
			    provider_event_id = $2,
			    failure_reason = $3,
			    failed_at = $4,
			    version = $5
			WHERE transfer_id = $1 AND version < $5`,
			e.TransferID, e.ProviderEventID, e.Reason, e.FailedAt.UTC(), pe.StreamVersion,
		)
	}
	if err != nil {
		return fmt.Errorf("transfer_views apply %s: %w", pe.EventType, err)
	}
	return nil
}
