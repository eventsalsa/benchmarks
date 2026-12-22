package persistence

import (
	"context"
	"encoding/json"
	"testing"

	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
)

func TestExpenseApprovedUpcastDefaultsAndV2Preservation(t *testing.T) {
	t.Parallel()

	v1Payload, err := json.Marshal(eventsv1.ExpenseApproved{
		ExpenseID:   "exp-1",
		SubmitterID: "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 5000,
		ApprovedAt:  "2026-01-02T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("marshal v1: %v", err)
	}

	v1Persisted := store.PersistedEvent{
		EventType:    "ExpenseApproved",
		EventVersion: 1,
		Payload:      v1Payload,
	}
	decoded, err := FromESEventAs[any](v1Persisted)
	if err != nil {
		t.Fatalf("FromESEventAs v1: %v", err)
	}
	historical, ok := decoded.(eventsv1.ExpenseApproved)
	if !ok {
		t.Fatalf("decoded v1 type = %T, want eventsv1.ExpenseApproved", decoded)
	}
	upcasted, err := (eventsv2.ExpenseApproved{}).UpcastFrom(historical)
	if err != nil {
		t.Fatalf("UpcastFrom: %v", err)
	}
	if upcasted.Currency != eventsv2.DefaultCurrency || upcasted.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("upcasted defaults = %q/%q, want %q/%q", upcasted.Currency, upcasted.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
	if upcasted.ExpenseID != historical.ExpenseID || upcasted.SubmitterID != historical.SubmitterID ||
		upcasted.ApproverID != historical.ApproverID || upcasted.AmountCents != historical.AmountCents ||
		upcasted.ApprovedAt != historical.ApprovedAt {
		t.Fatalf("upcasted event lost v1 fields: %+v", upcasted)
	}

	codec, err := NewExpenseCodec()
	if err != nil {
		t.Fatalf("NewExpenseCodec: %v", err)
	}
	decodedCodec, err := codec.Decode(context.Background(), nil, []store.PersistedEvent{v1Persisted})
	if err != nil {
		t.Fatalf("codec Decode v1: %v", err)
	}
	decodedUpcasted, ok := decodedCodec[0].(eventsv2.ExpenseApproved)
	if !ok {
		t.Fatalf("codec decoded v1 type = %T, want eventsv2.ExpenseApproved", decodedCodec[0])
	}
	if decodedUpcasted.Currency != eventsv2.DefaultCurrency || decodedUpcasted.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("codec decoded defaults = %q/%q, want %q/%q", decodedUpcasted.Currency, decodedUpcasted.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}

	v2Payload, err := json.Marshal(eventsv2.ExpenseApproved{
		ExpenseID:   "exp-2",
		SubmitterID: "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 7000,
		Currency:    "EUR",
		CostCenter:  "ENG",
		ApprovedAt:  "2026-01-03T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("marshal v2: %v", err)
	}
	decodedV2, err := FromESEventAs[any](store.PersistedEvent{
		EventType:    "ExpenseApproved",
		EventVersion: 2,
		Payload:      v2Payload,
	})
	if err != nil {
		t.Fatalf("FromESEventAs v2: %v", err)
	}
	live, ok := decodedV2.(eventsv2.ExpenseApproved)
	if !ok {
		t.Fatalf("decoded v2 type = %T, want eventsv2.ExpenseApproved", decodedV2)
	}
	if live.Currency != "EUR" || live.CostCenter != "ENG" {
		t.Fatalf("v2 fields = %q/%q, want EUR/ENG", live.Currency, live.CostCenter)
	}
	blank := eventsv2.ExpenseApproved{Currency: " ", CostCenter: ""}.WithDefaults()
	if blank.Currency != eventsv2.DefaultCurrency || blank.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("WithDefaults = %q/%q, want %q/%q", blank.Currency, blank.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
}
