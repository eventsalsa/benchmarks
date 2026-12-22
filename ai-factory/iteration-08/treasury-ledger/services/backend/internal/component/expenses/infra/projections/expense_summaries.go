package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
	"treasury-ledger/backend/internal/component/expenses/infra/persistence"
)

// ExpenseSummaries is the inline PostgreSQL projection for expenses.expense_summaries.
type ExpenseSummaries struct{}

const upsertExpenseSubmitted = `
INSERT INTO expenses.expense_summaries (
	expense_id, submitter_id, amount_cents, description, status,
	approver_id, reason, receipt_ids, version, updated_at
) VALUES ($1, $2, $3, $4, 'submitted', '', '', '{}', $5, $6)
ON CONFLICT (expense_id) DO UPDATE SET
	submitter_id = EXCLUDED.submitter_id,
	amount_cents = EXCLUDED.amount_cents,
	description = EXCLUDED.description,
	status = 'submitted',
	version = EXCLUDED.version,
	updated_at = EXCLUDED.updated_at
WHERE expenses.expense_summaries.version < EXCLUDED.version`

const updateExpenseReceiptAttached = `
UPDATE expenses.expense_summaries
SET receipt_ids = CASE
		WHEN $2 = ANY(receipt_ids) THEN receipt_ids
		ELSE array_append(receipt_ids, $2)
	END,
	version = $3,
	updated_at = $4
WHERE expense_id = $1 AND version < $3`

const updateExpenseApproved = `
UPDATE expenses.expense_summaries
SET status = 'approved',
	approver_id = $2,
	version = $3,
	updated_at = $4
WHERE expense_id = $1 AND version < $3`

const updateExpenseRejected = `
UPDATE expenses.expense_summaries
SET status = 'rejected',
	approver_id = $2,
	reason = $3,
	version = $4,
	updated_at = $5
WHERE expense_id = $1 AND version < $4`

// Handle applies one persisted expense event inside the write transaction.
func (ExpenseSummaries) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	decoded, err := persistence.FromESEventAs[any](event)
	if err != nil {
		return err
	}

	switch ev := decoded.(type) {
	case eventsv1.ExpenseSubmitted:
		_, err = tx.Exec(ctx, upsertExpenseSubmitted,
			ev.ExpenseID, ev.SubmitterID, ev.AmountCents, ev.Description,
			event.StreamVersion, event.CreatedAt,
		)
		return err
	case eventsv1.ReceiptAttached:
		_, err = tx.Exec(ctx, updateExpenseReceiptAttached,
			ev.ExpenseID, ev.ReceiptID, event.StreamVersion, event.CreatedAt,
		)
		return err
	case eventsv1.ExpenseApproved:
		_, err = tx.Exec(ctx, updateExpenseApproved,
			ev.ExpenseID, ev.ApproverID, event.StreamVersion, event.CreatedAt,
		)
		return err
	case eventsv2.ExpenseApproved:
		_, err = tx.Exec(ctx, updateExpenseApproved,
			ev.ExpenseID, ev.ApproverID, event.StreamVersion, event.CreatedAt,
		)
		return err
	case eventsv1.ExpenseRejected:
		_, err = tx.Exec(ctx, updateExpenseRejected,
			ev.ExpenseID, ev.ApproverID, ev.Reason, event.StreamVersion, event.CreatedAt,
		)
		return err
	default:
		return fmt.Errorf("expense_summaries: unsupported event type %T", decoded)
	}
}
