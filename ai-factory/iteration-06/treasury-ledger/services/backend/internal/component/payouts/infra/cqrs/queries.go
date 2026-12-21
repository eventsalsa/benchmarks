package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/queries"
)

// RegisterQueries binds read-side payouts queries against payout_ledger.
func RegisterQueries(bus *query.Bus, pool *pgxpool.Pool) error {
	return query.Register[*queries.GetPayout, *queries.PayoutLedgerEntry](bus, query.Func[*queries.GetPayout, *queries.PayoutLedgerEntry](
		func(ctx context.Context, q *queries.GetPayout) (*queries.PayoutLedgerEntry, error) {
			return getPayout(ctx, pool, q.GetPayoutId())
		},
	))
}

func getPayout(ctx context.Context, pool *pgxpool.Pool, payoutID string) (*queries.PayoutLedgerEntry, error) {
	var row *queries.PayoutLedgerEntry
	err := cqrspostgres.InReadTx(ctx, pool, func(txCtx context.Context, tx pgx.Tx) error {
		var entry queries.PayoutLedgerEntry
		scanErr := tx.QueryRow(txCtx, `
			SELECT payout_id, expense_id, employee_id, amount_cents, currency, status,
			       gateway_ref, reason, queued_at, executed_at, failed_at, version, cost_center
			FROM payouts.payout_ledger
			WHERE payout_id = $1
		`, payoutID).Scan(
			&entry.PayoutId,
			&entry.ExpenseId,
			&entry.EmployeeId,
			&entry.AmountCents,
			&entry.Currency,
			&entry.Status,
			&entry.GatewayRef,
			&entry.Reason,
			&entry.QueuedAt,
			&entry.ExecutedAt,
			&entry.FailedAt,
			&entry.Version,
			&entry.CostCenter,
		)
		if scanErr != nil {
			if errors.Is(scanErr, pgx.ErrNoRows) {
				return public.ErrPayoutNotFound
			}
			return scanErr
		}
		row = &entry
		return nil
	})
	if err != nil {
		return nil, err
	}
	return row, nil
}
