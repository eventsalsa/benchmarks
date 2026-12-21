package persistence

import (
	"testing"

	"eventsalsa.dev/store"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

func TestFromExpenseApproved_UpcastsV1AndPreservesV2(t *testing.T) {
	v1 := store.PersistedEvent{
		EventType:    "ExpenseApproved",
		EventVersion: 1,
		Payload: []byte(`{"expense_id":"exp-v1","employee_id":"emp-1","approver_id":"mgr-1",` +
			`"amount_cents":12500,"currency":"","approved_at":"2025-01-01T12:00:00Z"}`),
	}
	raw, err := FromESEventAs[any](v1)
	if err != nil {
		t.Fatalf("FromESEventAs v1: %v", err)
	}
	if _, ok := raw.(eventsv1.ExpenseApproved); !ok {
		t.Fatalf("raw v1 decode type = %T, want eventsv1.ExpenseApproved", raw)
	}
	got, err := FromExpenseApproved(v1)
	if err != nil {
		t.Fatalf("FromExpenseApproved v1: %v", err)
	}
	want := eventsv2.ExpenseApproved{
		ExpenseID:   "exp-v1",
		EmployeeID:  "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 12500,
		Currency:    "USD",
		CostCenter:  "GENERAL",
		ApprovedAt:  "2025-01-01T12:00:00Z",
	}
	if got != want {
		t.Fatalf("upcast v1 = %#v, want %#v", got, want)
	}

	v2 := store.PersistedEvent{
		EventType:    "ExpenseApproved",
		EventVersion: 2,
		Payload: []byte(`{"expense_id":"exp-v2","employee_id":"emp-1","approver_id":"mgr-1",` +
			`"amount_cents":8800,"currency":"EUR","cost_center":"TREASURY-OPS",` +
			`"approved_at":"2026-02-01T12:00:00Z"}`),
	}
	rawV2, err := FromESEventAs[any](v2)
	if err != nil {
		t.Fatalf("FromESEventAs v2: %v", err)
	}
	if _, ok := rawV2.(eventsv2.ExpenseApproved); !ok {
		t.Fatalf("raw v2 decode type = %T, want eventsv2.ExpenseApproved", rawV2)
	}
	gotV2, err := FromExpenseApproved(v2)
	if err != nil {
		t.Fatalf("FromExpenseApproved v2: %v", err)
	}
	if gotV2.CostCenter != "TREASURY-OPS" || gotV2.Currency != "EUR" {
		t.Fatalf("v2 decode = %#v, want TREASURY-OPS EUR", gotV2)
	}
}
