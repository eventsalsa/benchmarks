package persistence

import (
	"testing"

	"eventsalsa.dev/store"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

func TestFromPayoutQueued_UpcastsV1AndPreservesV2(t *testing.T) {
	v1 := store.PersistedEvent{
		EventType:    "PayoutQueued",
		EventVersion: 1,
		Payload: []byte(`{"payout_id":"payout-exp-v1","expense_id":"exp-v1","employee_id":"emp-1",` +
			`"amount_cents":12500,"currency":"","queued_at":"2025-01-01T12:00:01Z"}`),
	}
	raw, err := FromESEventAs[any](v1)
	if err != nil {
		t.Fatalf("FromESEventAs v1: %v", err)
	}
	if _, ok := raw.(eventsv1.PayoutQueued); !ok {
		t.Fatalf("raw v1 decode type = %T, want eventsv1.PayoutQueued", raw)
	}
	got, err := FromPayoutQueued(v1)
	if err != nil {
		t.Fatalf("FromPayoutQueued v1: %v", err)
	}
	want := eventsv2.PayoutQueued{
		PayoutID:    "payout-exp-v1",
		ExpenseID:   "exp-v1",
		EmployeeID:  "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		CostCenter:  "GENERAL",
		QueuedAt:    "2025-01-01T12:00:01Z",
	}
	if got != want {
		t.Fatalf("upcast v1 = %#v, want %#v", got, want)
	}
	eur := store.PersistedEvent{
		EventType:    "PayoutQueued",
		EventVersion: 1,
		Payload: []byte(`{"payout_id":"payout-exp-eur","expense_id":"exp-eur","employee_id":"emp-1",` +
			`"amount_cents":4200,"currency":"EUR","queued_at":"2025-01-01T12:00:01Z"}`),
	}
	gotEUR, err := FromPayoutQueued(eur)
	if err != nil {
		t.Fatalf("FromPayoutQueued v1 EUR: %v", err)
	}
	if gotEUR.Currency != "EUR" || gotEUR.CostCenter != "GENERAL" {
		t.Fatalf("upcast v1 EUR = %#v, want EUR GENERAL", gotEUR)
	}

	v2 := store.PersistedEvent{
		EventType:    "PayoutQueued",
		EventVersion: 2,
		Payload: []byte(`{"payout_id":"payout-exp-v2","expense_id":"exp-v2","employee_id":"emp-1",` +
			`"amount_cents":8800,"currency":"EUR","cost_center":"TREASURY-OPS",` +
			`"queued_at":"2026-02-01T12:00:01Z"}`),
	}
	rawV2, err := FromESEventAs[any](v2)
	if err != nil {
		t.Fatalf("FromESEventAs v2: %v", err)
	}
	if _, ok := rawV2.(eventsv2.PayoutQueued); !ok {
		t.Fatalf("raw v2 decode type = %T, want eventsv2.PayoutQueued", rawV2)
	}
	gotV2, err := FromPayoutQueued(v2)
	if err != nil {
		t.Fatalf("FromPayoutQueued v2: %v", err)
	}
	if gotV2.CostCenter != "TREASURY-OPS" || gotV2.Currency != "EUR" {
		t.Fatalf("v2 decode = %#v, want TREASURY-OPS EUR", gotV2)
	}
}
