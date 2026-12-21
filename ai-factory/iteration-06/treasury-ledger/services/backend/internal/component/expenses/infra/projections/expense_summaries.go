// Package projections holds read-model projections for expenses.
package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
)

// ExpenseSummaries is the inline projection maintaining expenses.expense_summaries.
type ExpenseSummaries struct{}

// NewExpenseSummaries constructs the inline expense summaries projection.
func NewExpenseSummaries() *ExpenseSummaries {
	return &ExpenseSummaries{}
}

// Name returns the projection name declared in the choreography specification.
func (*ExpenseSummaries) Name() string {
	return "expense_summaries"
}

// Handle applies one persisted expense event inside the command write transaction.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.Projection value contract
func (*ExpenseSummaries) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "ExpenseSubmitted":
		return applySubmitted(ctx, tx, event)
	case "ExpenseReceiptAttached":
		return applyReceiptAttached(ctx, tx, event)
	case "ExpenseApproved":
		return applyApproved(ctx, tx, event)
	case "ExpenseRejected":
		return applyRejected(ctx, tx, event)
	default:
		return fmt.Errorf("expense_summaries: unsupported event type %q", event.EventType)
	}
}

func applySubmitted(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev v1.ExpenseSubmitted
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO expenses.expense_summaries (
			expense_id, employee_id, amount_cents, currency, description, status,
			receipt_count, submitted_at, version
		) VALUES ($1, $2, $3, $4, $5, 'Submitted', 0, $6, $7)
		ON CONFLICT (expense_id) DO UPDATE SET
			employee_id = EXCLUDED.employee_id,
			amount_cents = EXCLUDED.amount_cents,
			currency = EXCLUDED.currency,
			description = EXCLUDED.description,
			status = 'Submitted',
			submitted_at = EXCLUDED.submitted_at,
			version = EXCLUDED.version
		WHERE expenses.expense_summaries.version < EXCLUDED.version
	`, ev.ExpenseID, ev.EmployeeID, ev.AmountCents, ev.Currency, ev.Description, ev.SubmittedAt, event.StreamVersion)
	return err
}

func applyReceiptAttached(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev v1.ExpenseReceiptAttached
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE expenses.expense_summaries
		SET receipt_count = receipt_count + 1, version = $2
		WHERE expense_id = $1 AND version < $2
	`, ev.ExpenseID, event.StreamVersion)
	return err
}

func applyApproved(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	ev, err := persistence.FromExpenseApproved(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE expenses.expense_summaries
		SET status = 'Approved', approver_id = $2, approved_at = $3, cost_center = $4, version = $5
		WHERE expense_id = $1 AND version < $5
	`, ev.ExpenseID, ev.ApproverID, ev.ApprovedAt, ev.CostCenter, event.StreamVersion)
	return err
}

func applyRejected(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev v1.ExpenseRejected
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE expenses.expense_summaries
		SET status = 'Rejected', approver_id = $2, rejection_reason = $3, rejected_at = $4, version = $5
		WHERE expense_id = $1 AND version < $5
	`, ev.ExpenseID, ev.ApproverID, ev.Reason, ev.RejectedAt, event.StreamVersion)
	return err
}
