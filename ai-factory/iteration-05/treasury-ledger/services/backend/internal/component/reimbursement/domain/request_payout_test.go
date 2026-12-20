package domain

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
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
		Currency: "USD", RequestedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}

	zero := base
	zero.AmountCents = 0
	spec.When("exp-1", zero, DecideRequestPayout).ThenErrorIs(ErrInvalidAmount)

	minValid := base
	minValid.AmountCents = 1
	spec.When("exp-1", minValid, DecideRequestPayout).Then(v1.PayoutRequested{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD",
		AmountCents: 1, RequestedAt: minValid.RequestedAt,
	})

	maxValid := base
	maxValid.AmountCents = 10_000_000
	spec.When("exp-1", maxValid, DecideRequestPayout).Then(v1.PayoutRequested{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD",
		AmountCents: 10_000_000, RequestedAt: maxValid.RequestedAt,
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
			Currency: currency, AmountCents: 500, RequestedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
		spec.When("exp-1", cmd, DecideRequestPayout).Then(v1.PayoutRequested{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: currency,
			AmountCents: 500, RequestedAt: cmd.RequestedAt,
		})
	}
	for _, currency := range []string{"usd", "JPY", "", "GB"} {
		cmd := RequestPayout{
			ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1",
			Currency: currency, AmountCents: 500, RequestedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
		spec.When("exp-1", cmd, DecideRequestPayout).ThenErrorIs(ErrInvalidCurrency)
	}
}

func TestRequestPayoutRule4IdempotentInEveryStatus(t *testing.T) {
	spec := reimbursementSpec(t)
	cmd := RequestPayout{
		ReimbursementID: "exp-1", ExpenseID: "exp-1", EmployeeID: "emp-1",
		Currency: "USD", AmountCents: 500, RequestedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC),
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
