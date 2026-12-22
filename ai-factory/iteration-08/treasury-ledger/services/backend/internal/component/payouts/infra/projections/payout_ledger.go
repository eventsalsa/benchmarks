package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
	"treasury-ledger/backend/internal/component/payouts/infra/persistence"
)

// PayoutLedger is the async PostgreSQL projection for payouts.payout_ledger.
type PayoutLedger struct{}

var _ consumer.TxProjection = PayoutLedger{}

// Name returns the unique consumer handler name for the payout ledger projection.
func (PayoutLedger) Name() string {
	return "payout_ledger"
}

const upsertPayoutQueued = `
INSERT INTO payouts.payout_ledger (
	payout_id, expense_id, recipient_id, amount_cents, status, version, updated_at
) VALUES ($1, $2, $3, $4, 'queued', $5, $6)
ON CONFLICT (payout_id) DO UPDATE SET
	expense_id = EXCLUDED.expense_id,
	recipient_id = EXCLUDED.recipient_id,
	amount_cents = EXCLUDED.amount_cents,
	status = 'queued',
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE payouts.payout_ledger.version < EXCLUDED.version`

const upsertPayoutPrepared = `
INSERT INTO payouts.payout_ledger (
	payout_id, amount_cents, status, idempotency_key, version, updated_at
) VALUES ($1, $2, 'prepared', $3, $4, $5)
ON CONFLICT (payout_id) DO UPDATE SET
	amount_cents = EXCLUDED.amount_cents,
	status = 'prepared',
	idempotency_key = EXCLUDED.idempotency_key,
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE payouts.payout_ledger.version < EXCLUDED.version`

const upsertPayoutAuditRecorded = `
INSERT INTO payouts.payout_ledger (
	payout_id, expense_id, amount_cents, status, audit_id, version, updated_at
) VALUES ($1, $2, $3, 'recorded', $4, $5, $6)
ON CONFLICT (payout_id) DO UPDATE SET
	expense_id = EXCLUDED.expense_id,
	amount_cents = EXCLUDED.amount_cents,
	audit_id = EXCLUDED.audit_id,
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE payouts.payout_ledger.version < EXCLUDED.version`

const upsertPayoutSubmitted = `
INSERT INTO payouts.payout_ledger (
	payout_id, status, external_ref, version, updated_at
) VALUES ($1, 'submitted', $2, $3, $4)
ON CONFLICT (payout_id) DO UPDATE SET
	status = 'submitted',
	external_ref = EXCLUDED.external_ref,
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE payouts.payout_ledger.version < EXCLUDED.version`

const upsertPayoutSettled = `
INSERT INTO payouts.payout_ledger (
	payout_id, status, external_ref, version, updated_at
) VALUES ($1, 'settled', $2, $3, $4)
ON CONFLICT (payout_id) DO UPDATE SET
	status = 'settled',
	external_ref = EXCLUDED.external_ref,
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE payouts.payout_ledger.version < EXCLUDED.version`

const upsertPayoutFailed = `
INSERT INTO payouts.payout_ledger (
	payout_id, status, failure_code, reason, version, updated_at
) VALUES ($1, 'failed', $2, $3, $4, $5)
ON CONFLICT (payout_id) DO UPDATE SET
	status = 'failed',
	failure_code = EXCLUDED.failure_code,
	reason = EXCLUDED.reason,
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE payouts.payout_ledger.version < EXCLUDED.version`

const upsertPayoutRetried = `
INSERT INTO payouts.payout_ledger (
	payout_id, status, retry_count, version, updated_at
) VALUES ($1, 'retrying', $2, $3, $4)
ON CONFLICT (payout_id) DO UPDATE SET
	status = 'retrying',
	retry_count = EXCLUDED.retry_count,
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE payouts.payout_ledger.version < EXCLUDED.version`

// Handle applies one persisted payout event inside the daemon checkpoint transaction.
func (PayoutLedger) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := persistence.FromESEventAs[any](event)
	if err != nil {
		return err
	}

	switch ev := decoded.(type) {
	case eventsv1.PayoutQueued:
		_, err = tx.Exec(ctx, upsertPayoutQueued,
			ev.PayoutID, ev.ExpenseID, ev.RecipientID, ev.AmountCents,
			event.GlobalPosition, event.CreatedAt,
		)
		return err
	case eventsv2.PayoutQueued:
		_, err = tx.Exec(ctx, upsertPayoutQueued,
			ev.PayoutID, ev.ExpenseID, ev.RecipientID, ev.AmountCents,
			event.GlobalPosition, event.CreatedAt,
		)
		return err
	case eventsv1.PayoutSubmissionPrepared:
		_, err = tx.Exec(ctx, upsertPayoutPrepared,
			ev.PayoutID, ev.AmountCents, ev.IdempotencyKey,
			event.GlobalPosition, event.CreatedAt,
		)
		return err
	case eventsv1.PayoutAuditRecorded:
		_, err = tx.Exec(ctx, upsertPayoutAuditRecorded,
			ev.PayoutID, ev.ExpenseID, ev.AmountCents, ev.AuditID,
			event.GlobalPosition, event.CreatedAt,
		)
		return err
	case eventsv1.PayoutSubmitted:
		_, err = tx.Exec(ctx, upsertPayoutSubmitted,
			ev.PayoutID, ev.ExternalRef, event.GlobalPosition, event.CreatedAt,
		)
		return err
	case eventsv1.PayoutSettled:
		_, err = tx.Exec(ctx, upsertPayoutSettled,
			ev.PayoutID, ev.ExternalRef, event.GlobalPosition, event.CreatedAt,
		)
		return err
	case eventsv1.PayoutFailed:
		_, err = tx.Exec(ctx, upsertPayoutFailed,
			ev.PayoutID, ev.FailureCode, ev.Reason,
			event.GlobalPosition, event.CreatedAt,
		)
		return err
	case eventsv1.PayoutRetried:
		_, err = tx.Exec(ctx, upsertPayoutRetried,
			ev.PayoutID, ev.RetryCount, event.GlobalPosition, event.CreatedAt,
		)
		return err
	default:
		return fmt.Errorf("payout_ledger: unsupported event type %T", decoded)
	}
}
