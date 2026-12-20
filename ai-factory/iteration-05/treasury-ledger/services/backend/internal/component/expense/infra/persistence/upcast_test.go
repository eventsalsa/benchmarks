package persistence

import (
	"encoding/json"
	"testing"
	"time"

	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v2"
)

func TestFromESEventAsUpcastsV1ExpenseApprovedToV2(t *testing.T) {
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	payload, err := json.Marshal(v1.ExpenseApproved{
		ExpenseID:  "exp-1",
		EmployeeID: "emp-1",
		ApproverID: "fin-1",
		Currency:   "USD",
		TotalCents: 1_000,
		ApprovedAt: approvedAt,
	})
	if err != nil {
		t.Fatalf("marshal v1 event: %v", err)
	}
	decoded, err := FromESEventAs[any](store.PersistedEvent{
		EventType:    "ExpenseApproved",
		EventVersion: 1,
		Payload:      payload,
	})
	if err != nil {
		t.Fatalf("FromESEventAs[any]: %v", err)
	}
	ev, ok := decoded.(v2.ExpenseApproved)
	if !ok {
		t.Fatalf("decoded event type = %T, want v2.ExpenseApproved", decoded)
	}
	if ev.CostCenter != "UNASSIGNED" {
		t.Fatalf("CostCenter = %q, want UNASSIGNED", ev.CostCenter)
	}
	if ev.ExpenseID != "exp-1" || ev.TotalCents != 1_000 || !ev.ApprovedAt.Equal(approvedAt) {
		t.Fatalf("upcast lost fields: %+v", ev)
	}
}

func TestUpcastSnapshotV1ToV2Approved(t *testing.T) {
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	payload, err := json.Marshal(domain.State{
		ID:         "exp-1",
		EmployeeID: "emp-1",
		Currency:   "USD",
		Status:     domain.StatusApproved,
		ApproverID: "fin-1",
		ApprovedAt: approvedAt,
		TotalCents: 1_000,
	})
	if err != nil {
		t.Fatalf("marshal v1 snapshot: %v", err)
	}
	raw, err := UpcastSnapshotV1ToV2(1, payload)
	if err != nil {
		t.Fatalf("UpcastSnapshotV1ToV2: %v", err)
	}
	var got domain.State
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal upcasted snapshot: %v", err)
	}
	if got.CostCenter != "UNASSIGNED" {
		t.Fatalf("CostCenter = %q, want UNASSIGNED", got.CostCenter)
	}
	if got.Status != domain.StatusApproved || got.ApproverID != "fin-1" {
		t.Fatalf("upcast lost fields: %+v", got)
	}
}

func TestUpcastSnapshotV1ToV2LeavesNonApprovedCostCenterEmpty(t *testing.T) {
	for _, status := range []domain.Status{domain.StatusPending, domain.StatusRejected} {
		payload, err := json.Marshal(domain.State{
			ID:     "exp-1",
			Status: status,
		})
		if err != nil {
			t.Fatalf("marshal v1 snapshot: %v", err)
		}
		raw, err := UpcastSnapshotV1ToV2(1, payload)
		if err != nil {
			t.Fatalf("UpcastSnapshotV1ToV2(%s): %v", status, err)
		}
		var got domain.State
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal upcasted snapshot: %v", err)
		}
		if got.CostCenter != "" {
			t.Fatalf("status %s CostCenter = %q, want empty", status, got.CostCenter)
		}
	}
}
