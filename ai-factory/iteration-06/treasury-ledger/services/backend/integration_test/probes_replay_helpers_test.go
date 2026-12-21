//go:build integration

package integration_test

import (
	"context"
	"testing"

	"eventsalsa.dev/store"

	expensesv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	expensesv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
	expensespersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
	payoutsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	payoutsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
	payoutspersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
)

func decodeApprovedEvent(t *testing.T, events []store.PersistedEvent, wantRawV1 bool) expensesv2.ExpenseApproved {
	t.Helper()
	for _, pe := range events {
		if pe.EventType != "ExpenseApproved" {
			continue
		}
		raw, err := expensespersistence.FromESEventAs[any](pe)
		if err != nil {
			t.Fatalf("FromESEventAs v%d: %v", pe.EventVersion, err)
		}
		_, isV1 := raw.(expensesv1.ExpenseApproved)
		if isV1 != wantRawV1 {
			t.Fatalf("raw decode type = %T, want raw v1 = %v", raw, wantRawV1)
		}
		decoded, decErr := expensespersistence.FromExpenseApproved(pe)
		if decErr != nil {
			t.Fatalf("FromExpenseApproved v%d: %v", pe.EventVersion, decErr)
		}
		return decoded
	}
	t.Fatal("no ExpenseApproved event found")
	return expensesv2.ExpenseApproved{}
}

func decodeQueuedEvent(t *testing.T, events []store.PersistedEvent, wantRawV1 bool) payoutsv2.PayoutQueued {
	t.Helper()
	for _, pe := range events {
		if pe.EventType != "PayoutQueued" {
			continue
		}
		raw, err := payoutspersistence.FromESEventAs[any](pe)
		if err != nil {
			t.Fatalf("FromESEventAs v%d: %v", pe.EventVersion, err)
		}
		_, isV1 := raw.(payoutsv1.PayoutQueued)
		if isV1 != wantRawV1 {
			t.Fatalf("raw decode type = %T, want raw v1 = %v", raw, wantRawV1)
		}
		decoded, decErr := payoutspersistence.FromPayoutQueued(pe)
		if decErr != nil {
			t.Fatalf("FromPayoutQueued v%d: %v", pe.EventVersion, decErr)
		}
		return decoded
	}
	t.Fatal("no PayoutQueued event found")
	return payoutsv2.PayoutQueued{}
}

func requireSummaryRow(
	t *testing.T, table, id, wantCostCenter, wantCurrency, wantStatus string,
) {
	t.Helper()
	keyColumn := "expense_id"
	if table == "payouts.payout_ledger" {
		keyColumn = "payout_id"
	}
	var costCenter, currency, status string
	if err := testPool.QueryRow(context.Background(),
		`SELECT cost_center, currency, status FROM `+table+` WHERE `+keyColumn+` = $1`, id,
	).Scan(&costCenter, &currency, &status); err != nil {
		t.Fatalf("query %s %s: %v", table, id, err)
	}
	if costCenter != wantCostCenter || currency != wantCurrency || status != wantStatus {
		t.Fatalf("%s %s = cost_center %q currency %q status %q, want %s/%s/%s",
			table, id, costCenter, currency, status, wantCostCenter, wantCurrency, wantStatus)
	}
}
