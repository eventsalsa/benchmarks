package persistence

import (
	"encoding/json"
	"testing"
	"time"

	"eventsalsa.dev/store"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v2"
)

func TestFromESEventAsUpcastsV1PayoutRequestedToV2(t *testing.T) {
	requestedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	payload, err := json.Marshal(v1.PayoutRequested{
		ReimbursementID: "exp-1",
		ExpenseID:       "exp-1",
		EmployeeID:      "emp-1",
		Currency:        "USD",
		AmountCents:     1_000,
		RequestedAt:     requestedAt,
	})
	if err != nil {
		t.Fatalf("marshal v1 event: %v", err)
	}
	decoded, err := FromESEventAs[any](store.PersistedEvent{
		EventType:    "PayoutRequested",
		EventVersion: 1,
		Payload:      payload,
	})
	if err != nil {
		t.Fatalf("FromESEventAs[any]: %v", err)
	}
	ev, ok := decoded.(v2.PayoutRequested)
	if !ok {
		t.Fatalf("decoded event type = %T, want v2.PayoutRequested", decoded)
	}
	if ev.CostCenter != "UNASSIGNED" {
		t.Fatalf("CostCenter = %q, want UNASSIGNED", ev.CostCenter)
	}
	if ev.ReimbursementID != "exp-1" || ev.AmountCents != 1_000 || !ev.RequestedAt.Equal(requestedAt) {
		t.Fatalf("upcast lost fields: %+v", ev)
	}
}
