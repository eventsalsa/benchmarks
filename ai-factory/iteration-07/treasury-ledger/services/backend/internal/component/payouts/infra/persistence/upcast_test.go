package persistence

import (
	"encoding/json"
	"testing"

	"eventsalsa.dev/store"

	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

func TestHistoricalPayoutQueuedV1DecodeUpcastsToV2(t *testing.T) {
	pe := store.PersistedEvent{
		EventType:    "PayoutQueued",
		EventVersion: 1,
		Payload: []byte(`{
			"payout_id": "payout-exp-1",
			"expense_id": "exp-1",
			"submitter_id": "emp-1",
			"amount_cents": 12500,
			"currency": ""
		}`),
	}

	decoded, err := DecodeEvent(pe)
	if err != nil {
		t.Fatalf("DecodeEvent: %v", err)
	}
	upcasted, ok := decoded.(eventsv2.PayoutQueued)
	if !ok {
		t.Fatalf("decoded event type = %T, want eventsv2.PayoutQueued", decoded)
	}
	if upcasted.Currency != "USD" || upcasted.CostCenter != "GENERAL" {
		t.Fatalf("upcasted event = %+v, want currency USD and cost_center GENERAL", upcasted)
	}
	if upcasted.PayoutID != "payout-exp-1" || upcasted.ExpenseID != "exp-1" || upcasted.SubmitterID != "emp-1" || upcasted.AmountCents != 12500 {
		t.Fatalf("unexpected upcasted fields: %+v", upcasted)
	}
}

func TestDecodePayoutQueuedV2PreservesCostCenter(t *testing.T) {
	pe := store.PersistedEvent{
		EventType:    "PayoutQueued",
		EventVersion: 2,
		Payload: []byte(`{
			"payout_id": "payout-exp-1",
			"expense_id": "exp-1",
			"submitter_id": "emp-1",
			"amount_cents": 12500,
			"currency": "EUR",
			"cost_center": "ENG-42"
		}`),
	}

	decoded, err := DecodeEvent(pe)
	if err != nil {
		t.Fatalf("DecodeEvent: %v", err)
	}
	event, ok := decoded.(eventsv2.PayoutQueued)
	if !ok {
		t.Fatalf("decoded event type = %T, want eventsv2.PayoutQueued", decoded)
	}
	if event.Currency != "EUR" || event.CostCenter != "ENG-42" {
		t.Fatalf("decoded v2 event = %+v, want currency EUR and cost_center ENG-42", event)
	}
}

func TestMarshalEventPayoutQueuedV2(t *testing.T) {
	eventType, version, payload, err := MarshalEvent(eventsv2.PayoutQueued{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		SubmitterID: "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		CostCenter:  "ENG-42",
	})
	if err != nil {
		t.Fatalf("MarshalEvent: %v", err)
	}
	if eventType != "PayoutQueued" || version != 2 {
		t.Fatalf("MarshalEvent = (%q, %d), want (PayoutQueued, 2)", eventType, version)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if decoded["cost_center"] != "ENG-42" || decoded["currency"] != "USD" {
		t.Fatalf("unexpected payload: %s", string(payload))
	}
}
