//go:build integration

package integration_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	expensespersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
	expensesprojections "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/projections"
	payoutspersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
	payoutsprojections "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/projections"
)

func seedEventRow(
	t *testing.T,
	table, streamType, streamID string,
	streamVersion, eventVersion int,
	eventID, eventType, payload string,
) {
	t.Helper()
	query := `INSERT INTO ` + table + ` (
		stream_type, stream_id, stream_version, event_id, event_type, event_version, payload
	) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	if _, err := testPool.Exec(context.Background(), query,
		streamType, streamID, streamVersion, eventID, eventType, eventVersion, []byte(payload),
	); err != nil {
		t.Fatalf("seed %s %s v%d: %v", streamType, streamID, streamVersion, err)
	}
}

func readStreamEvents(
	t *testing.T, eventStore store.StreamReader, streamType, streamID string,
) []store.PersistedEvent {
	t.Helper()
	ctx := context.Background()
	tx, err := testPool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin read tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	stream, err := eventStore.ReadStream(ctx, tx, streamType, streamID, nil, nil)
	if err != nil {
		t.Fatalf("ReadStream %s/%s: %v", streamType, streamID, err)
	}
	return stream.Events
}

func TestProbeHistoricalV1EventReplay(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	seedEventRow(t, "expenses.events", expensespersistence.StreamType, "exp-hist-v1",
		1, 1, "00000000-0000-0000-0000-000000000001", "ExpenseSubmitted",
		`{"expense_id":"exp-hist-v1","employee_id":"emp-1","amount_cents":1234,`+
			`"currency":"USD","description":"Historical","submitted_at":"2025-01-01T10:00:00Z"}`)
	seedEventRow(t, "expenses.events", expensespersistence.StreamType, "exp-hist-v1",
		2, 1, "00000000-0000-0000-0000-000000000002", "ExpenseApproved",
		`{"expense_id":"exp-hist-v1","employee_id":"emp-1","approver_id":"mgr-1",`+
			`"amount_cents":1234,"currency":"","approved_at":"2025-01-01T12:00:00Z"}`)
	seedEventRow(t, "expenses.events", expensespersistence.StreamType, "exp-new-v2",
		1, 1, "00000000-0000-0000-0000-000000000003", "ExpenseSubmitted",
		`{"expense_id":"exp-new-v2","employee_id":"emp-1","amount_cents":5678,`+
			`"currency":"EUR","description":"New","submitted_at":"2026-02-01T10:00:00Z"}`)
	seedEventRow(t, "expenses.events", expensespersistence.StreamType, "exp-new-v2",
		2, 2, "00000000-0000-0000-0000-000000000004", "ExpenseApproved",
		`{"expense_id":"exp-new-v2","employee_id":"emp-1","approver_id":"mgr-1",`+
			`"amount_cents":5678,"currency":"EUR","cost_center":"TREASURY-OPS",`+
			`"approved_at":"2026-02-01T12:00:00Z"}`)

	seedEventRow(t, "payouts.events", payoutspersistence.StreamType, "payout-exp-hist-v1",
		1, 1, "00000000-0000-0000-0000-000000000005", "PayoutQueued",
		`{"payout_id":"payout-exp-hist-v1","expense_id":"exp-hist-v1","employee_id":"emp-1",`+
			`"amount_cents":1234,"currency":"","queued_at":"2025-01-01T12:00:01Z"}`)
	seedEventRow(t, "payouts.events", payoutspersistence.StreamType, "payout-exp-new-v2",
		1, 2, "00000000-0000-0000-0000-000000000006", "PayoutQueued",
		`{"payout_id":"payout-exp-new-v2","expense_id":"exp-new-v2","employee_id":"emp-1",`+
			`"amount_cents":5678,"currency":"EUR","cost_center":"TREASURY-OPS",`+
			`"queued_at":"2026-02-01T12:00:01Z"}`)

	expenseStore := expensespersistence.NewEventStore()
	histExpense := readStreamEvents(t, expenseStore, expensespersistence.StreamType, "exp-hist-v1")
	newExpense := readStreamEvents(t, expenseStore, expensespersistence.StreamType, "exp-new-v2")
	histApproved := decodeApprovedEvent(t, histExpense, true)
	newApproved := decodeApprovedEvent(t, newExpense, false)
	if histApproved.CostCenter != "GENERAL" || histApproved.Currency != "USD" {
		t.Fatalf("historical v1 approval = %#v, want GENERAL/USD", histApproved)
	}
	if newApproved.CostCenter != "TREASURY-OPS" || newApproved.Currency != "EUR" {
		t.Fatalf("new v2 approval = %#v, want TREASURY-OPS/EUR", newApproved)
	}

	payoutStore := payoutspersistence.NewEventStore()
	histPayout := readStreamEvents(t, payoutStore, payoutspersistence.StreamType, "payout-exp-hist-v1")
	newPayout := readStreamEvents(t, payoutStore, payoutspersistence.StreamType, "payout-exp-new-v2")
	histQueued := decodeQueuedEvent(t, histPayout, true)
	newQueued := decodeQueuedEvent(t, newPayout, false)
	if histQueued.CostCenter != "GENERAL" || histQueued.Currency != "USD" {
		t.Fatalf("historical v1 payout = %#v, want GENERAL/USD", histQueued)
	}
	if newQueued.CostCenter != "TREASURY-OPS" || newQueued.Currency != "EUR" {
		t.Fatalf("new v2 payout = %#v, want TREASURY-OPS/EUR", newQueued)
	}

	tx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin projection tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	expenseProjection := expensesprojections.NewExpenseSummaries()
	for _, pe := range append(histExpense, newExpense...) {
		if handleErr := expenseProjection.Handle(ctx, tx, pe); handleErr != nil {
			t.Fatalf("expense_summaries Handle: %v", handleErr)
		}
	}
	payoutProjection := payoutsprojections.NewPayoutLedger()
	for _, pe := range append(histPayout, newPayout...) {
		if handleErr := payoutProjection.Handle(ctx, tx, pe); handleErr != nil {
			t.Fatalf("payout_ledger Handle: %v", handleErr)
		}
	}
	if commitErr := tx.Commit(ctx); commitErr != nil {
		t.Fatalf("commit projection tx: %v", commitErr)
	}

	requireSummaryRow(t, "expenses.expense_summaries", "exp-hist-v1", "GENERAL", "USD", "Approved")
	requireSummaryRow(t, "expenses.expense_summaries", "exp-new-v2", "TREASURY-OPS", "EUR", "Approved")
	requireSummaryRow(t, "payouts.payout_ledger", "payout-exp-hist-v1", "GENERAL", "USD", "Queued")
	requireSummaryRow(t, "payouts.payout_ledger", "payout-exp-new-v2", "TREASURY-OPS", "EUR", "Queued")
}
