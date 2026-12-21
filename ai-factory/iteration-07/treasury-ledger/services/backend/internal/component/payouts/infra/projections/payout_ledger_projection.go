package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
)

// PayoutLedgerProjection maintains payouts.payout_ledger asynchronously inside checkpoint transactions.
type PayoutLedgerProjection struct{}

var _ consumer.TxProjection = (*PayoutLedgerProjection)(nil)

// NewPayoutLedgerProjection builds the async payout_ledger projection.
func NewPayoutLedgerProjection() *PayoutLedgerProjection {
	return &PayoutLedgerProjection{}
}

// Name returns the projection checkpoint name.
func (p *PayoutLedgerProjection) Name() string {
	return "payout_ledger"
}

// Handle applies one persisted Payout event to payouts.payout_ledger.
func (p *PayoutLedgerProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := persistence.DecodeEvent(event)
	if err != nil {
		return fmt.Errorf("decode %s: %w", event.EventType, err)
	}

	switch ev := decoded.(type) {
	case eventsv1.PayoutQueued:
		return applyPayoutQueued(ctx, tx, eventsv2.UpcastFrom(ev), event.StreamVersion)
	case eventsv2.PayoutQueued:
		return applyPayoutQueued(ctx, tx, ev, event.StreamVersion)
	case eventsv1.PayoutSettled:
		_, err = tx.Exec(ctx, `
			UPDATE payouts.payout_ledger
			SET status = $2,
				bank_reference = $3,
				last_webhook_id = $4,
				version = $5,
				updated_at = NOW()
			WHERE payout_id = $1 AND version < $5`,
			ev.PayoutID, string(domain.StatusSettled), ev.BankReference, ev.WebhookID, event.StreamVersion)
		return err
	case eventsv1.PayoutDeferred:
		_, err = tx.Exec(ctx, `
			UPDATE payouts.payout_ledger
			SET status = $2,
				failure_reason = $3,
				last_webhook_id = $4,
				version = $5,
				updated_at = NOW()
			WHERE payout_id = $1 AND version < $5`,
			ev.PayoutID, string(domain.StatusDeferred), ev.Reason, ev.WebhookID, event.StreamVersion)
		return err
	case eventsv1.PayoutRetried:
		_, err = tx.Exec(ctx, `
			UPDATE payouts.payout_ledger
			SET status = $2,
				attempt_count = $3,
				requested_by = $4,
				version = $5,
				updated_at = NOW()
			WHERE payout_id = $1 AND version < $5`,
			ev.PayoutID, string(domain.StatusQueued), ev.AttemptCount, ev.RequestedBy, event.StreamVersion)
		return err
	case eventsv1.PayoutFailed:
		_, err = tx.Exec(ctx, `
			UPDATE payouts.payout_ledger
			SET status = $2,
				failure_reason = $3,
				version = $4,
				updated_at = NOW()
			WHERE payout_id = $1 AND version < $4`,
			ev.PayoutID, string(domain.StatusFailed), ev.Reason, event.StreamVersion)
		return err
	default:
		return fmt.Errorf("unsupported payout event %T", decoded)
	}
}

func applyPayoutQueued(
	ctx context.Context,
	tx pgx.Tx,
	ev eventsv2.PayoutQueued,
	streamVersion int64,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO payouts.payout_ledger (
			payout_id, expense_id, submitter_id, amount_cents, currency, cost_center, status,
			bank_reference, failure_reason, last_webhook_id, requested_by, attempt_count, version, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, '', '', '', '', 1, $8, NOW())
		ON CONFLICT (payout_id) DO UPDATE SET
			expense_id = EXCLUDED.expense_id,
			submitter_id = EXCLUDED.submitter_id,
			amount_cents = EXCLUDED.amount_cents,
			currency = EXCLUDED.currency,
			cost_center = EXCLUDED.cost_center,
			status = EXCLUDED.status,
			attempt_count = EXCLUDED.attempt_count,
			version = EXCLUDED.version,
			updated_at = NOW()
		WHERE payouts.payout_ledger.version < EXCLUDED.version`,
		ev.PayoutID, ev.ExpenseID, ev.SubmitterID, ev.AmountCents, ev.Currency, ev.CostCenter,
		string(domain.StatusQueued), streamVersion)
	return err
}
