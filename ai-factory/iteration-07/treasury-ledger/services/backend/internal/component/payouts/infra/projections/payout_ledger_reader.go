package projections

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public/queries"
)

// PayoutLedgerReader reads payouts.payout_ledger inside explicit transactions.
type PayoutLedgerReader struct{}

// NewPayoutLedgerReader builds a read repository for payout ledger rows.
func NewPayoutLedgerReader() *PayoutLedgerReader {
	return &PayoutLedgerReader{}
}

// GetTx reads one payout ledger row using tx.
func (r *PayoutLedgerReader) GetTx(ctx context.Context, tx pgx.Tx, payoutID string) (queries.PayoutLedgerEntry, error) {
	row := tx.QueryRow(ctx, `
		SELECT payout_id, expense_id, submitter_id, amount_cents, currency, cost_center, status,
			bank_reference, failure_reason, last_webhook_id, requested_by, attempt_count, version, updated_at
		FROM payouts.payout_ledger
		WHERE payout_id = $1`, payoutID)

	var entry queries.PayoutLedgerEntry
	if err := row.Scan(
		&entry.PayoutID,
		&entry.ExpenseID,
		&entry.SubmitterID,
		&entry.AmountCents,
		&entry.Currency,
		&entry.CostCenter,
		&entry.Status,
		&entry.BankReference,
		&entry.FailureReason,
		&entry.LastWebhookID,
		&entry.RequestedBy,
		&entry.AttemptCount,
		&entry.Version,
		&entry.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return queries.PayoutLedgerEntry{}, public.ErrPayoutNotFound
		}
		return queries.PayoutLedgerEntry{}, err
	}
	return entry, nil
}

// ListTx reads all payout ledger rows using tx.
func (r *PayoutLedgerReader) ListTx(ctx context.Context, tx pgx.Tx) ([]queries.PayoutLedgerEntry, error) {
	rows, err := tx.Query(ctx, `
		SELECT payout_id, expense_id, submitter_id, amount_cents, currency, cost_center, status,
			bank_reference, failure_reason, last_webhook_id, requested_by, attempt_count, version, updated_at
		FROM payouts.payout_ledger
		ORDER BY payout_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]queries.PayoutLedgerEntry, 0)
	for rows.Next() {
		var entry queries.PayoutLedgerEntry
		if scanErr := rows.Scan(
			&entry.PayoutID,
			&entry.ExpenseID,
			&entry.SubmitterID,
			&entry.AmountCents,
			&entry.Currency,
			&entry.CostCenter,
			&entry.Status,
			&entry.BankReference,
			&entry.FailureReason,
			&entry.LastWebhookID,
			&entry.RequestedBy,
			&entry.AttemptCount,
			&entry.Version,
			&entry.UpdatedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		entries = append(entries, entry)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	return entries, nil
}
