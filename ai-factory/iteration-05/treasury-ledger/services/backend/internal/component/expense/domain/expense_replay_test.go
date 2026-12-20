package domain

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

func TestStateReplayMatchesSnapshotRoundTrip(t *testing.T) {
	approvedAt := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	events := []any{
		v1.ExpenseSubmitted{
			ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "EUR",
			TotalCents: 1_000, Description: "Client dinner",
		},
		v1.ReceiptLineAdded{ExpenseID: "exp-1", LineID: "line-1", Merchant: "Cafe", AmountCents: 250},
		v1.ReceiptLineAdded{ExpenseID: "exp-1", LineID: "line-2", Merchant: "Bistro", AmountCents: 500},
		v1.ExpenseApproved{
			ExpenseID: "exp-1", EmployeeID: "emp-1", ApproverID: "fin-1",
			Currency: "EUR", TotalCents: 1_750, ApprovedAt: approvedAt,
		},
	}
	state := Initial("exp-1")
	for _, event := range events {
		state = Evolve(state, event)
	}

	payload, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal snapshot state: %v", err)
	}
	var restored State
	if err := json.Unmarshal(payload, &restored); err != nil {
		t.Fatalf("unmarshal snapshot state: %v", err)
	}
	if !reflect.DeepEqual(state, restored) {
		t.Fatalf("snapshot round trip mismatch:\n got: %+v\nwant: %+v", restored, state)
	}
	if restored.Status != StatusApproved || restored.TotalCents != 1_750 || len(restored.Lines) != 2 {
		t.Fatalf("unexpected replayed state: %+v", restored)
	}
	if restored.CostCenter != "UNASSIGNED" {
		t.Fatalf("v1 ExpenseApproved cost_center = %q, want UNASSIGNED", restored.CostCenter)
	}
}
