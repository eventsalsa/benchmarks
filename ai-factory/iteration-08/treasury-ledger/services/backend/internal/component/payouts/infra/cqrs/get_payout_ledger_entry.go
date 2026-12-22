package cqrs

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/payouts/public"
	"treasury-ledger/backend/internal/component/payouts/public/queries"
)

const getPayoutLedgerEntrySQL = `
SELECT payout_id, expense_id, recipient_id, amount_cents, status,
	audit_id, idempotency_key, external_ref, failure_code, reason,
	retry_count, updated_at
FROM payouts.payout_ledger
WHERE payout_id = $1`

type getPayoutLedgerEntryHandler struct {
	db cqrspostgres.TxBeginner
}

func registerGetPayoutLedgerEntry(bus *query.Bus, db cqrspostgres.TxBeginner) error {
	return query.Register[queries.GetPayoutLedgerEntry, queries.PayoutLedgerEntry](bus, getPayoutLedgerEntryHandler{db: db})
}

func (h getPayoutLedgerEntryHandler) Handle(ctx context.Context, q queries.GetPayoutLedgerEntry) (queries.PayoutLedgerEntry, error) {
	var entry queries.PayoutLedgerEntry
	var updatedAt time.Time
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		scanErr := tx.QueryRow(txCtx, getPayoutLedgerEntrySQL, q.PayoutID).Scan(
			&entry.PayoutID,
			&entry.ExpenseID,
			&entry.RecipientID,
			&entry.AmountCents,
			&entry.Status,
			&entry.AuditID,
			&entry.IdempotencyKey,
			&entry.ExternalRef,
			&entry.FailureCode,
			&entry.Reason,
			&entry.RetryCount,
			&updatedAt,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrPayoutNotFound
		}
		return scanErr
	})
	if err != nil {
		return queries.PayoutLedgerEntry{}, err
	}
	entry.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return entry, nil
}
