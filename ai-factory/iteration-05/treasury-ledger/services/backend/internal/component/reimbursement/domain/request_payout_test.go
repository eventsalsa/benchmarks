package domain

import (
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v2"
)

func reimbursementSpec(t *testing.T) *spectest.Spec[State, any] {
	t.Helper()
	return spectest.For[State, any](t, Initial, Evolve)
}

func requestedEvent(id string) v1.PayoutRequested {
	return v1.PayoutRequested{
		ReimbursementID: id,
		ExpenseID:       id,
		EmployeeID:      "emp-1",
		Currency:        "USD",
		AmountCents:     1_000,
		RequestedAt:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
}

func TestRequestPayoutRule2AmountBounds(t *testing.T) {
	spec := reimbursementSpec(t)
	base := RequestPayout{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1",
		Currency: "USD", CostCenter: "CC-100", RequestedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}

	zero := base
	zero.AmountCents = 0
	spec.When("exp-1", zero, DecideRequestPayout).ThenErrorIs(ErrInvalidAmount)

	minValid := base
	minValid.AmountCents = 1
	spec.When("exp-1", minValid, DecideRequestPayout).Then(v2.PayoutRequested{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD",
		AmountCents: 1, CostCenter: "CC-100", RequestedAt: minValid.RequestedAt,
	})

	maxValid := base
	maxValid.AmountCents = 10_000_000
	spec.When("exp-1", maxValid, DecideRequestPayout).Then(v2.PayoutRequested{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD",
		AmountCents: 10_000_000, CostCenter: "CC-100", RequestedAt: maxValid.RequestedAt,
	})

	over := base
	over.AmountCents = 10_000_001
	spec.When("exp-1", over, DecideRequestPayout).ThenErrorIs(ErrInvalidAmount)
}

func TestRequestPayoutRule3Currencies(t *testing.T) {
	spec := reimbursementSpec(t)
	for _, currency := range []string{"USD", "EUR", "GBP"} {
		cmd := RequestPayout{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1",
			Currency: currency, AmountCents: 500, CostCenter: "CC-100", RequestedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
		spec.When("exp-1", cmd, DecideRequestPayout).Then(v2.PayoutRequested{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: currency,
			AmountCents: 500, CostCenter: "CC-100", RequestedAt: cmd.RequestedAt,
		})
	}
	for _, currency := range []string{"usd", "JPY", "", "GB"} {
		cmd := RequestPayout{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1",
			Currency: currency, AmountCents: 500, CostCenter: "CC-100", RequestedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
		spec.When("exp-1", cmd, DecideRequestPayout).ThenErrorIs(ErrInvalidCurrency)
	}
}

func TestRequestPayoutRule4CostCenterValidation(t *testing.T) {
	spec := reimbursementSpec(t)
	base := RequestPayout{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1",
		Currency: "USD", AmountCents: 500, RequestedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}

	for _, invalid := range []string{"", "   ", strings.Repeat("C", 65)} {
		cmd := base
		cmd.CostCenter = invalid
		spec.When("exp-1", cmd, DecideRequestPayout).ThenErrorIs(ErrInvalidCostCenter)
	}

	for _, valid := range []string{"A", strings.Repeat("C", 64), "  CC-ENG-100  "} {
		cmd := base
		cmd.CostCenter = valid
		trimmed := strings.TrimSpace(valid)
		spec.When("exp-1", cmd, DecideRequestPayout).Then(v2.PayoutRequested{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD",
			AmountCents: 500, CostCenter: trimmed, RequestedAt: cmd.RequestedAt,
		})
	}
}

func TestRequestPayoutRule5IdempotentInEveryStatus(t *testing.T) {
	spec := reimbursementSpec(t)
	cmd := RequestPayout{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1",
		Currency: "USD", AmountCents: 500, CostCenter: "CC-100", RequestedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC),
	}

	requested := spec.Given(requestedEvent("exp-1"))
	requested.When("exp-1", cmd, DecideRequestPayout).ThenNoEvents()

	succeeded := spec.Given(
		requestedEvent("exp-1"),
		v1.PayoutSucceeded{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", BankReference: "bank-1",
			SettledAt: time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC),
		},
	)
	succeeded.When("exp-1", cmd, DecideRequestPayout).ThenNoEvents()

	failed := spec.Given(
		requestedEvent("exp-1"),
		v1.PayoutFailed{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", FailureReason: "declined",
			FailedAt: time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC),
		},
	)
	failed.When("exp-1", cmd, DecideRequestPayout).ThenNoEvents()
}

func TestPayoutRequestedV1UpcastDefaultsCostCenter(t *testing.T) {
	legacy := requestedEvent("exp-1")
	upcasted := v2.Upcast(legacy)
	if upcasted.CostCenter != "UNASSIGNED" {
		t.Fatalf("upcasted CostCenter = %q, want UNASSIGNED", upcasted.CostCenter)
	}
	if upcasted.ReimbursementID != legacy.ReimbursementID || upcasted.AmountCents != legacy.AmountCents {
		t.Fatalf("upcast lost fields: %+v", upcasted)
	}
	state := Evolve(Initial("exp-1"), legacy)
	if state.CostCenter != "UNASSIGNED" {
		t.Fatalf("replayed v1 state CostCenter = %q, want UNASSIGNED", state.CostCenter)
	}
}
