package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensev1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	expensev2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v2"
)

type ExpenseSummaries struct{}

func NewExpenseSummaries() *ExpenseSummaries {
	return &ExpenseSummaries{}
}

func (p *ExpenseSummaries) Name() string {
	return "expense_summaries"
}

func (p *ExpenseSummaries) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "ExpenseSubmitted":
		return p.applySubmitted(ctx, tx, event)
	case "ReceiptLineAdded":
		return p.applyReceiptLineAdded(ctx, tx, event)
	case "ExpenseApproved":
		return p.applyApproved(ctx, tx, event)
	case "ExpenseRejected":
		return p.applyRejected(ctx, tx, event)
	default:
		return nil
	}
}

func (p *ExpenseSummaries) applySubmitted(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev expensev1.ExpenseSubmitted
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO expense.expense_summaries (
			expense_id, employee_id, currency, description, total_cents, status, version
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (expense_id) DO UPDATE SET
			employee_id = EXCLUDED.employee_id,
			currency = EXCLUDED.currency,
			description = EXCLUDED.description,
			total_cents = EXCLUDED.total_cents,
			status = EXCLUDED.status,
			version = EXCLUDED.version
		WHERE expense.expense_summaries.version < EXCLUDED.version
	`, ev.ExpenseID, ev.EmployeeID, ev.Currency, ev.Description, ev.TotalCents, string(domain.StatusPending), event.StreamVersion)
	return err
}

func (p *ExpenseSummaries) applyReceiptLineAdded(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev expensev1.ReceiptLineAdded
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE expense.expense_summaries
		SET total_cents = total_cents + $2, version = $3
		WHERE expense_id = $1 AND version < $3
	`, ev.ExpenseID, ev.AmountCents, event.StreamVersion)
	return err
}

func (p *ExpenseSummaries) applyApproved(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev expensev2.ExpenseApproved
	switch event.EventVersion {
	case 1:
		var legacy expensev1.ExpenseApproved
		if err := json.Unmarshal(event.Payload, &legacy); err != nil {
			return err
		}
		ev = expensev2.Upcast(legacy)
	case 2:
		if err := json.Unmarshal(event.Payload, &ev); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported ExpenseApproved event version %d", event.EventVersion)
	}
	_, err := tx.Exec(ctx, `
		UPDATE expense.expense_summaries
		SET status = $2, approver_id = $3, approved_at = $4, cost_center = $5, version = $6
		WHERE expense_id = $1 AND version < $6
	`, ev.ExpenseID, string(domain.StatusApproved), ev.ApproverID, ev.ApprovedAt, ev.CostCenter, event.StreamVersion)
	return err
}

func (p *ExpenseSummaries) applyRejected(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev expensev1.ExpenseRejected
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE expense.expense_summaries
		SET status = $2, rejection_reason = $3, rejected_at = $4, version = $5
		WHERE expense_id = $1 AND version < $5
	`, ev.ExpenseID, string(domain.StatusRejected), ev.Reason, ev.RejectedAt, event.StreamVersion)
	return err
}

var _ cqrspostgres.Projection = (*ExpenseSummaries)(nil)
