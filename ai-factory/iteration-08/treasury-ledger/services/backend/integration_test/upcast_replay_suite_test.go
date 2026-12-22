//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
	"uuid"

	cqrsper "eventsalsa.dev/cqrs/persistence"

	expensesdomain "treasury-ledger/backend/internal/component/expenses/domain"
	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
	expensespersistence "treasury-ledger/backend/internal/component/expenses/infra/persistence"
	expensesprojections "treasury-ledger/backend/internal/component/expenses/infra/projections"
	payoutsdomain "treasury-ledger/backend/internal/component/payouts/domain"
	payoutseventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	payoutseventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
	payoutspersistence "treasury-ledger/backend/internal/component/payouts/infra/persistence"
)

func TestUpcastReplayFromRawEventStoreRows(t *testing.T) {
	resetDB(t)
	nodesBefore := len(testRecorder.RawNodes())
	ctx := context.Background()

	const (
		v1ExpenseID = "exp-upcast-v1"
		v2ExpenseID = "exp-upcast-v2"
		v1PayoutID  = "payout-exp-upcast-v1"
		v2PayoutID  = "payout-exp-upcast-v2"
	)

	insertRawEvent(t, "expenses", expensespersistence.StreamTypeExpense, v1ExpenseID, 1, "ExpenseApproved", 1, eventsv1.ExpenseApproved{
		ExpenseID:   v1ExpenseID,
		SubmitterID: userEmp1,
		ApproverID:  userMgr1,
		AmountCents: 5000,
		ApprovedAt:  "2026-01-02T00:00:00Z",
	})
	insertRawEvent(t, "expenses", expensespersistence.StreamTypeExpense, v2ExpenseID, 1, "ExpenseApproved", 2, eventsv2.ExpenseApproved{
		ExpenseID:   v2ExpenseID,
		SubmitterID: userEmp1,
		ApproverID:  userMgr1,
		AmountCents: 7000,
		Currency:    "EUR",
		CostCenter:  "ENG",
		ApprovedAt:  "2026-01-03T00:00:00Z",
	})
	insertRawEvent(t, "payouts", payoutspersistence.StreamTypePayout, v1PayoutID, 1, "PayoutQueued", 1, payoutseventsv1.PayoutQueued{
		PayoutID:    v1PayoutID,
		ExpenseID:   "exp-upcast-v1",
		RecipientID: userEmp1,
		AmountCents: 5000,
		QueuedAt:    "2026-01-02T01:00:00Z",
	})
	insertRawEvent(t, "payouts", payoutspersistence.StreamTypePayout, v2PayoutID, 1, "PayoutQueued", 2, payoutseventsv2.PayoutQueued{
		PayoutID:    v2PayoutID,
		ExpenseID:   "exp-upcast-v2",
		RecipientID: userEmp1,
		AmountCents: 7000,
		Currency:    "EUR",
		CostCenter:  "ENG",
		QueuedAt:    "2026-01-03T01:00:00Z",
	})

	v1Expense := loadExpenseAggregate(t, ctx, v1ExpenseID)
	if v1Expense.Status != expensesdomain.ExpenseStatusApproved ||
		v1Expense.ApproverID != userMgr1 ||
		v1Expense.Currency != eventsv2.DefaultCurrency ||
		v1Expense.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("v1 expense aggregate = %+v, want approved/%s/%s", v1Expense, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
	v2Expense := loadExpenseAggregate(t, ctx, v2ExpenseID)
	if v2Expense.Status != expensesdomain.ExpenseStatusApproved ||
		v2Expense.Currency != "EUR" ||
		v2Expense.CostCenter != "ENG" {
		t.Fatalf("v2 expense aggregate = %+v, want approved/EUR/ENG", v2Expense)
	}

	v1Payout := loadPayoutAggregate(t, ctx, v1PayoutID)
	if v1Payout.Status != payoutsdomain.PayoutStatusQueued ||
		v1Payout.Currency != payoutseventsv2.DefaultCurrency ||
		v1Payout.CostCenter != payoutseventsv2.DefaultCostCenter {
		t.Fatalf("v1 payout aggregate = %+v, want queued/%s/%s", v1Payout, payoutseventsv2.DefaultCurrency, payoutseventsv2.DefaultCostCenter)
	}
	v2Payout := loadPayoutAggregate(t, ctx, v2PayoutID)
	if v2Payout.Status != payoutsdomain.PayoutStatusQueued ||
		v2Payout.Currency != "EUR" ||
		v2Payout.CostCenter != "ENG" {
		t.Fatalf("v2 payout aggregate = %+v, want queued/EUR/ENG", v2Payout)
	}

	if got := len(testRecorder.RawNodes()); got != nodesBefore {
		t.Fatalf("untraced upcast replay added %d trace nodes", got-nodesBefore)
	}
}

func insertRawEvent(
	t *testing.T,
	schema, streamType, streamID string,
	streamVersion int64,
	eventType string,
	eventVersion int,
	payload any,
) {
	t.Helper()

	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal %s: %v", eventType, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	insertEvent := fmt.Sprintf(`
INSERT INTO %s.events (
	stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata, created_at
) VALUES ($1, $2, $3, $4::text::uuid, $5, $6, $7, '{}'::jsonb, $8)`, schema)
	if _, err := testPool.Exec(
		ctx,
		insertEvent,
		streamType,
		streamID,
		streamVersion,
		uuid.New().String(),
		eventType,
		eventVersion,
		encoded,
		time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	); err != nil {
		t.Fatalf("insert %s event for %s: %v", schema, streamID, err)
	}

	upsertHead := fmt.Sprintf(`
INSERT INTO %s.stream_heads (stream_type, stream_id, stream_version)
VALUES ($1, $2, $3)
ON CONFLICT (stream_type, stream_id) DO UPDATE SET
	stream_version = EXCLUDED.stream_version,
	updated_at = NOW()`, schema)
	if _, err := testPool.Exec(ctx, upsertHead, streamType, streamID, streamVersion); err != nil {
		t.Fatalf("upsert %s stream head for %s: %v", schema, streamID, err)
	}
}

func loadExpenseAggregate(t *testing.T, ctx context.Context, expenseID string) expensesdomain.Expense {
	t.Helper()

	adapter, err := expensespersistence.NewExpenseAdapter(
		testPool,
		expensespersistence.NewEventStore(),
		expensespersistence.NewSnapshotStore(),
		expensesprojections.ExpenseSummaries{},
	)
	if err != nil {
		t.Fatalf("new expense adapter: %v", err)
	}

	var loaded expensesdomain.Expense
	handler, err := cqrsper.NewCommandHandler(
		adapter,
		func(cmd expensesdomain.ApproveExpense) string { return cmd.ExpenseID },
		func(state expensesdomain.Expense, _ expensesdomain.ApproveExpense) ([]any, error) {
			loaded = state
			return nil, nil
		},
	)
	if err != nil {
		t.Fatalf("new expense command handler: %v", err)
	}
	if err := handler.Handle(ctx, expensesdomain.ApproveExpense{ExpenseID: expenseID}); err != nil {
		t.Fatalf("load expense %s: %v", expenseID, err)
	}
	return loaded
}

func loadPayoutAggregate(t *testing.T, ctx context.Context, payoutID string) payoutsdomain.Payout {
	t.Helper()

	adapter, err := payoutspersistence.NewPayoutAdapter(
		testPool,
		payoutspersistence.NewEventStore(),
		payoutspersistence.NewSnapshotStore(),
	)
	if err != nil {
		t.Fatalf("new payout adapter: %v", err)
	}

	var loaded payoutsdomain.Payout
	handler, err := cqrsper.NewCommandHandler(
		adapter,
		func(cmd payoutsdomain.PrepareBankSubmission) string { return cmd.PayoutID },
		func(state payoutsdomain.Payout, _ payoutsdomain.PrepareBankSubmission) ([]any, error) {
			loaded = state
			return nil, nil
		},
	)
	if err != nil {
		t.Fatalf("new payout command handler: %v", err)
	}
	if err := handler.Handle(ctx, payoutsdomain.PrepareBankSubmission{PayoutID: payoutID}); err != nil {
		t.Fatalf("load payout %s: %v", payoutID, err)
	}
	return loaded
}
