package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
)

// ExpenseSummariesProjection maintains expenses.expense_summaries inside the write transaction.
type ExpenseSummariesProjection struct{}

// NewExpenseSummariesProjection builds the inline expense_summaries projection.
func NewExpenseSummariesProjection() *ExpenseSummariesProjection {
	return &ExpenseSummariesProjection{}
}

// Name returns the projection name used by the choreography specification.
func (p *ExpenseSummariesProjection) Name() string {
	return "expense_summaries"
}

// Handle applies one persisted Expense event to expenses.expense_summaries.
func (p *ExpenseSummariesProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := persistence.DecodeEvent(event)
	if err != nil {
		return fmt.Errorf("decode %s: %w", event.EventType, err)
	}

	switch ev := decoded.(type) {
	case eventsv1.ExpenseSubmitted:
		_, err = tx.Exec(ctx, `
			INSERT INTO expenses.expense_summaries (
				expense_id, submitter_id, title, amount_cents, currency, status,
				approver_id, rejection_reason, receipt_count, version, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, '', '', 0, $7, NOW())
			ON CONFLICT (expense_id) DO UPDATE SET
				submitter_id = EXCLUDED.submitter_id,
				title = EXCLUDED.title,
				amount_cents = EXCLUDED.amount_cents,
				currency = EXCLUDED.currency,
				status = EXCLUDED.status,
				version = EXCLUDED.version,
				updated_at = NOW()
			WHERE expenses.expense_summaries.version < EXCLUDED.version`,
			ev.ExpenseID, ev.SubmitterID, ev.Title, ev.AmountCents, ev.Currency,
			string(domain.StatusSubmitted), event.StreamVersion)
		return err
	case eventsv1.ReceiptAttached:
		_, err = tx.Exec(ctx, `
			UPDATE expenses.expense_summaries
			SET receipt_count = receipt_count + 1,
				version = $2,
				updated_at = NOW()
			WHERE expense_id = $1 AND version < $2`,
			ev.ExpenseID, event.StreamVersion)
		return err
	case eventsv1.ExpenseApproved:
		return applyExpenseApproved(ctx, tx, eventsv2.UpcastFrom(ev), event.StreamVersion)
	case eventsv2.ExpenseApproved:
		return applyExpenseApproved(ctx, tx, ev, event.StreamVersion)
	case eventsv1.ExpenseRejected:
		_, err = tx.Exec(ctx, `
			UPDATE expenses.expense_summaries
			SET status = $2,
				approver_id = $3,
				rejection_reason = $4,
				version = $5,
				updated_at = NOW()
			WHERE expense_id = $1 AND version < $5`,
			ev.ExpenseID, string(domain.StatusRejected), ev.ApproverID, ev.Reason, event.StreamVersion)
		return err
	default:
		return fmt.Errorf("unsupported expense event %T", decoded)
	}
}

func applyExpenseApproved(
	ctx context.Context,
	tx pgx.Tx,
	ev eventsv2.ExpenseApproved,
	streamVersion int64,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE expenses.expense_summaries
		SET status = $2,
			approver_id = $3,
			cost_center = $4,
			rejection_reason = '',
			version = $5,
			updated_at = NOW()
		WHERE expense_id = $1 AND version < $5`,
		ev.ExpenseID, string(domain.StatusApproved), ev.ApproverID, ev.CostCenter, streamVersion)
	return err
}
