// Package projections holds async read-model projections for payouts.
package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
)

// PayoutLedger is the async TxProjection maintaining payouts.payout_ledger.
type PayoutLedger struct{}

// NewPayoutLedger constructs the async payout ledger projection.
func NewPayoutLedger() *PayoutLedger {
	return &PayoutLedger{}
}

// Name returns the projection name declared in the choreography specification.
func (*PayoutLedger) Name() string {
	return "payout_ledger"
}

// Handle applies one persisted payout event inside the consumer checkpoint transaction.
//
//nolint:gocritic // hugeParam: matches consumer.TxProjection value contract
func (*PayoutLedger) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "PayoutQueued":
		return applyQueued(ctx, tx, event)
	case "PayoutExecuted":
		return applyExecuted(ctx, tx, event)
	case "PayoutFailed":
		return applyFailed(ctx, tx, event)
	default:
		return fmt.Errorf("payout_ledger: unsupported event type %q", event.EventType)
	}
}

func applyQueued(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	ev, err := persistence.FromPayoutQueued(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO payouts.payout_ledger (
			payout_id, expense_id, employee_id, amount_cents, currency, cost_center, status,
			gateway_ref, reason, queued_at, executed_at, failed_at, version
		) VALUES ($1, $2, $3, $4, $5, $6, 'Queued', '', '', $7, '', '', $8)
		ON CONFLICT (payout_id) DO UPDATE SET
			expense_id = EXCLUDED.expense_id,
			employee_id = EXCLUDED.employee_id,
			amount_cents = EXCLUDED.amount_cents,
			currency = EXCLUDED.currency,
			cost_center = EXCLUDED.cost_center,
			status = 'Queued',
			gateway_ref = '',
			reason = '',
			queued_at = EXCLUDED.queued_at,
			executed_at = '',
			failed_at = '',
			version = EXCLUDED.version
		WHERE payouts.payout_ledger.version < EXCLUDED.version
	`, ev.PayoutID, ev.ExpenseID, ev.EmployeeID, ev.AmountCents, ev.Currency, ev.CostCenter,
		ev.QueuedAt, event.StreamVersion)
	return err
}

func applyExecuted(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev v1.PayoutExecuted
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE payouts.payout_ledger
		SET status = 'Executed', gateway_ref = $2, executed_at = $3, version = $4
		WHERE payout_id = $1 AND version < $4
	`, ev.PayoutID, ev.GatewayRef, ev.ExecutedAt, event.StreamVersion)
	return err
}

func applyFailed(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev v1.PayoutFailed
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE payouts.payout_ledger
		SET status = 'Failed', reason = $2, failed_at = $3, version = $4
		WHERE payout_id = $1 AND version < $4
	`, ev.PayoutID, ev.Reason, ev.FailedAt, event.StreamVersion)
	return err
}
