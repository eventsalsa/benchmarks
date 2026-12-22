package cqrs

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/payouts/public/queries"
)

const listPayoutLedgerEntriesSQL = `
SELECT payout_id, expense_id, recipient_id, amount_cents, status,
	audit_id, idempotency_key, external_ref, failure_code, reason,
	retry_count, updated_at
FROM payouts.payout_ledger
ORDER BY payout_id ASC`

type listPayoutLedgerEntriesHandler struct {
	db cqrspostgres.TxBeginner
}

func registerListPayoutLedgerEntries(bus *query.Bus, db cqrspostgres.TxBeginner) error {
	return query.Register[queries.ListPayoutLedgerEntries, []queries.PayoutLedgerEntry](bus, listPayoutLedgerEntriesHandler{db: db})
}

func (h listPayoutLedgerEntriesHandler) Handle(ctx context.Context, _ queries.ListPayoutLedgerEntries) ([]queries.PayoutLedgerEntry, error) {
	entries := make([]queries.PayoutLedgerEntry, 0)
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		rows, queryErr := tx.Query(txCtx, listPayoutLedgerEntriesSQL)
		if queryErr != nil {
			return queryErr
		}
		defer rows.Close()

		for rows.Next() {
			var entry queries.PayoutLedgerEntry
			var updatedAt time.Time
			if scanErr := rows.Scan(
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
			); scanErr != nil {
				return scanErr
			}
			entry.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
			entries = append(entries, entry)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}
