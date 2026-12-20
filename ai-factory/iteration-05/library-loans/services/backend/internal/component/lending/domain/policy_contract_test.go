package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
)

func TestRule11ReturnDispositionPolicy(t *testing.T) {
	good := returnedEvent("good")
	action, err := domain.EvaluateReturnDisposition(good)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	restock, ok := action.(domain.RestockCopy)
	if !ok || restock.CopyID != copyID || restock.LoanID != loanID || restock.RestockedAt != good.ReturnedAt {
		t.Fatalf("unexpected good disposition: %#v", action)
	}

	damaged := returnedEvent("damaged")
	action, err = domain.EvaluateReturnDisposition(damaged)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	quarantine, ok := action.(domain.QuarantineDamagedCopy)
	if !ok || quarantine.CopyID != copyID || quarantine.LoanID != loanID ||
		quarantine.Reason != "damaged on return" || quarantine.QuarantinedAt != damaged.ReturnedAt {
		t.Fatalf("unexpected damaged disposition: %#v", action)
	}

	invalidCondition := returnedEvent("broken")
	action, err = domain.EvaluateReturnDisposition(invalidCondition)
	if err == nil || action != nil {
		t.Fatalf("expected invalid condition error, got action=%#v err=%v", action, err)
	}
	if err != domain.ErrInvalidReturnCondition {
		t.Fatalf("unexpected error: %v", err)
	}

	invalidTimestamp := returnedEvent("good")
	invalidTimestamp.ReturnedAt = "not-a-timestamp"
	action, err = domain.EvaluateReturnDisposition(invalidTimestamp)
	if err == nil || action != nil {
		t.Fatalf("expected invalid timestamp error, got action=%#v err=%v", action, err)
	}
	if err != domain.ErrInvalidReturnCondition {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRule14LoanReturnedContractSurface(t *testing.T) {
	ev := returnedEvent("good")
	newSpec(t).Given(catalogedEvent(), checkedOutEvent()).
		When(copyID, validReturn(), domain.DecideReturnCopy).Then(ev)
	if ev.EventName() != "LoanReturned" {
		t.Fatalf("unexpected event name: %q", ev.EventName())
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []string{"copy_id", "loan_id", "returned_by", "condition", "returned_at"}
	if len(fields) != len(want) {
		t.Fatalf("unexpected contract fields: %v", fields)
	}
	for _, key := range want {
		if _, ok := fields[key]; !ok {
			t.Fatalf("missing contract field %q in %v", key, fields)
		}
	}
}
