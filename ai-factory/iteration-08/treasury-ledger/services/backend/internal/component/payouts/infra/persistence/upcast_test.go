package persistence

import (
	"context"
	"encoding/json"
	"testing"

	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
)

func TestPayoutQueuedUpcastDefaultsAndV2Preservation(t *testing.T) {
	t.Parallel()

	v1Payload, err := json.Marshal(eventsv1.PayoutQueued{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		RecipientID: "emp-1",
		AmountCents: 5000,
		QueuedAt:    "2026-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("marshal v1: %v", err)
	}

	v1Persisted := store.PersistedEvent{
		EventType:    "PayoutQueued",
		EventVersion: 1,
		Payload:      v1Payload,
	}
	decoded, err := FromESEventAs[any](v1Persisted)
	if err != nil {
		t.Fatalf("FromESEventAs v1: %v", err)
	}
	historical, ok := decoded.(eventsv1.PayoutQueued)
	if !ok {
		t.Fatalf("decoded v1 type = %T, want eventsv1.PayoutQueued", decoded)
	}
	upcasted, err := (eventsv2.PayoutQueued{}).UpcastFrom(historical)
	if err != nil {
		t.Fatalf("UpcastFrom: %v", err)
	}
	if upcasted.Currency != eventsv2.DefaultCurrency || upcasted.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("upcasted defaults = %q/%q, want %q/%q", upcasted.Currency, upcasted.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
	if upcasted.PayoutID != historical.PayoutID || upcasted.ExpenseID != historical.ExpenseID ||
		upcasted.RecipientID != historical.RecipientID || upcasted.AmountCents != historical.AmountCents ||
		upcasted.QueuedAt != historical.QueuedAt {
		t.Fatalf("upcasted event lost v1 fields: %+v", upcasted)
	}

	codec, err := NewPayoutCodec()
	if err != nil {
		t.Fatalf("NewPayoutCodec: %v", err)
	}
	decodedCodec, err := codec.Decode(context.Background(), nil, []store.PersistedEvent{v1Persisted})
	if err != nil {
		t.Fatalf("codec Decode v1: %v", err)
	}
	decodedUpcasted, ok := decodedCodec[0].(eventsv2.PayoutQueued)
	if !ok {
		t.Fatalf("codec decoded v1 type = %T, want eventsv2.PayoutQueued", decodedCodec[0])
	}
	if decodedUpcasted.Currency != eventsv2.DefaultCurrency || decodedUpcasted.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("codec decoded defaults = %q/%q, want %q/%q", decodedUpcasted.Currency, decodedUpcasted.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}

	v2Payload, err := json.Marshal(eventsv2.PayoutQueued{
		PayoutID:    "payout-exp-2",
		ExpenseID:   "exp-2",
		RecipientID: "emp-1",
		AmountCents: 7000,
		Currency:    "EUR",
		CostCenter:  "ENG",
		QueuedAt:    "2026-01-02T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("marshal v2: %v", err)
	}
	decodedV2, err := FromESEventAs[any](store.PersistedEvent{
		EventType:    "PayoutQueued",
		EventVersion: 2,
		Payload:      v2Payload,
	})
	if err != nil {
		t.Fatalf("FromESEventAs v2: %v", err)
	}
	live, ok := decodedV2.(eventsv2.PayoutQueued)
	if !ok {
		t.Fatalf("decoded v2 type = %T, want eventsv2.PayoutQueued", decodedV2)
	}
	if live.Currency != "EUR" || live.CostCenter != "ENG" {
		t.Fatalf("v2 fields = %q/%q, want EUR/ENG", live.Currency, live.CostCenter)
	}
	blank := eventsv2.PayoutQueued{Currency: " ", CostCenter: ""}.WithDefaults()
	if blank.Currency != eventsv2.DefaultCurrency || blank.CostCenter != eventsv2.DefaultCostCenter {
		t.Fatalf("WithDefaults = %q/%q, want %q/%q", blank.Currency, blank.CostCenter, eventsv2.DefaultCurrency, eventsv2.DefaultCostCenter)
	}
}
