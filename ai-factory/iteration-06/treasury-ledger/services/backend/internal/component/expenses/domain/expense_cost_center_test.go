package domain

import (
	"testing"

	"eventsalsa.dev/spectest"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

func TestExpenseWave2_ApproveCostCenterNormalization(t *testing.T) {
	cases := []struct {
		name       string
		costCenter string
		want       string
	}{
		{"omitted defaults GENERAL", "", "GENERAL"},
		{"blank defaults GENERAL", "   ", "GENERAL"},
		{"custom is trimmed", "  FIN-OPS  ", "FIN-OPS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validApprove()
			cmd.CostCenter = tc.costCenter
			want := approvedEvent()
			want.CostCenter = tc.want
			spectest.For(t, Initial, Evolve).
				Given(submittedEvent()).
				When("exp-1", cmd, DecideApproveExpense).
				Then(want)
		})
	}
}

func TestExpenseWave2_V1UpcastAndEvolveCompatibility(t *testing.T) {
	v1 := eventsv1.ExpenseApproved{
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 12500,
		Currency:    "",
		ApprovedAt:  "2026-01-01T12:00:00Z",
	}
	upcasted := eventsv2.ExpenseApproved{}.UpcastFrom(v1)
	if upcasted.Currency != "USD" || upcasted.CostCenter != "GENERAL" {
		t.Fatalf("upcast defaults = currency %q cost_center %q, want USD/GENERAL",
			upcasted.Currency, upcasted.CostCenter)
	}
	if upcasted.ExpenseID != v1.ExpenseID || upcasted.EmployeeID != v1.EmployeeID ||
		upcasted.ApproverID != v1.ApproverID || upcasted.AmountCents != v1.AmountCents ||
		upcasted.ApprovedAt != v1.ApprovedAt {
		t.Fatalf("upcast fields = %+v, want copied from %+v", upcasted, v1)
	}
	eur := v1
	eur.Currency = "EUR"
	if got := (eventsv2.ExpenseApproved{}).UpcastFrom(eur); got.Currency != "EUR" {
		t.Fatalf("upcast EUR currency = %q, want EUR", got.Currency)
	}

	state := Evolve(Initial("exp-1"), submittedEvent())
	state = Evolve(state, v1)
	if state.Status != StatusApproved || state.CostCenter != "GENERAL" || state.Currency != "USD" {
		t.Fatalf("v1 replay state = %#v, want Approved GENERAL USD", state)
	}

	v2 := approvedEvent()
	v2.Currency = "EUR"
	v2.CostCenter = "FIN-OPS"
	state = Evolve(Evolve(Initial("exp-1"), submittedEvent()), v2)
	if state.CostCenter != "FIN-OPS" || state.Currency != "EUR" {
		t.Fatalf("v2 replay state = %#v, want FIN-OPS EUR", state)
	}
}
