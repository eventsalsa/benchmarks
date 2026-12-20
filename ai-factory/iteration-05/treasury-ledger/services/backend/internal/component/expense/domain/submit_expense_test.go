package domain

import (
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

func expenseSpec(t *testing.T) *spectest.Spec[State, any] {
	t.Helper()
	return spectest.For[State, any](t, Initial, Evolve)
}

func submittedEvent(id, employeeID string) v1.ExpenseSubmitted {
	return v1.ExpenseSubmitted{
		ExpenseID:   id,
		EmployeeID:  employeeID,
		Currency:    "USD",
		TotalCents:  1_000,
		Description: "Client dinner",
	}
}

func TestSubmitExpenseRule1AmountBounds(t *testing.T) {
	spec := expenseSpec(t)
	base := SubmitExpense{ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD", Description: "travel"}

	invalid := base
	invalid.TotalCents = 0
	spec.When("exp-1", invalid, DecideSubmitExpense).ThenErrorIs(ErrInvalidAmount)

	minValid := base
	minValid.TotalCents = 1
	spec.When("exp-1", minValid, DecideSubmitExpense).Then(v1.ExpenseSubmitted{
		ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD", TotalCents: 1, Description: "travel",
	})

	maxValid := base
	maxValid.TotalCents = 10_000_000
	spec.When("exp-1", maxValid, DecideSubmitExpense).Then(v1.ExpenseSubmitted{
		ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD", TotalCents: 10_000_000, Description: "travel",
	})

	over := base
	over.TotalCents = 10_000_001
	spec.When("exp-1", over, DecideSubmitExpense).ThenErrorIs(ErrInvalidAmount)
}

func TestSubmitExpenseRule2Currencies(t *testing.T) {
	spec := expenseSpec(t)
	for _, currency := range []string{"USD", "EUR", "GBP"} {
		cmd := SubmitExpense{ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: currency, TotalCents: 500, Description: "travel"}
		spec.When("exp-1", cmd, DecideSubmitExpense).Then(v1.ExpenseSubmitted{
			ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: currency, TotalCents: 500, Description: "travel",
		})
	}
	for _, currency := range []string{"usd", "eur", "JPY", "", "US"} {
		cmd := SubmitExpense{ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: currency, TotalCents: 500, Description: "travel"}
		spec.When("exp-1", cmd, DecideSubmitExpense).ThenErrorIs(ErrInvalidCurrency)
	}
}

func TestSubmitExpenseRule3Description(t *testing.T) {
	spec := expenseSpec(t)
	base := SubmitExpense{ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD", TotalCents: 500}

	blank := base
	blank.Description = "   \t\n"
	spec.When("exp-1", blank, DecideSubmitExpense).ThenErrorIs(ErrEmptyDescription)

	exact200 := base
	exact200.Description = strings.Repeat("a", 200)
	spec.When("exp-1", exact200, DecideSubmitExpense).Then(v1.ExpenseSubmitted{
		ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD", TotalCents: 500, Description: exact200.Description,
	})

	over200 := base
	over200.Description = strings.Repeat("a", 201)
	spec.When("exp-1", over200, DecideSubmitExpense).ThenErrorIs(ErrEmptyDescription)

	trimmed := base
	trimmed.Description = "  lunch  "
	spec.When("exp-1", trimmed, DecideSubmitExpense).Then(v1.ExpenseSubmitted{
		ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD", TotalCents: 500, Description: "lunch",
	})
}

func TestSubmitExpenseRule4IdempotencyAndConflict(t *testing.T) {
	spec := expenseSpec(t)
	existing := submittedEvent("exp-1", "emp-1")

	pending := spec.Given(existing)
	same := SubmitExpense{
		ExpenseID: "exp-1", EmployeeID: "emp-1", Currency: "USD", TotalCents: 1_000, Description: "  Client dinner  ",
	}
	pending.When("exp-1", same, DecideSubmitExpense).ThenNoEvents()

	differentEmployee := same
	differentEmployee.EmployeeID = "emp-2"
	pending.When("exp-1", differentEmployee, DecideSubmitExpense).ThenErrorIs(ErrExpenseAlreadyExists)

	differentCurrency := same
	differentCurrency.Currency = "EUR"
	pending.When("exp-1", differentCurrency, DecideSubmitExpense).ThenErrorIs(ErrExpenseAlreadyExists)

	differentTotal := same
	differentTotal.TotalCents = 2_000
	pending.When("exp-1", differentTotal, DecideSubmitExpense).ThenErrorIs(ErrExpenseAlreadyExists)

	differentDescription := same
	differentDescription.Description = "Other"
	pending.When("exp-1", differentDescription, DecideSubmitExpense).ThenErrorIs(ErrExpenseAlreadyExists)

	approved := spec.Given(existing, v1.ExpenseApproved{
		ExpenseID: "exp-1", EmployeeID: "emp-1", ApproverID: "fin-1", Currency: "USD", TotalCents: 1_000,
		ApprovedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	})
	approved.When("exp-1", same, DecideSubmitExpense).ThenNoEvents()

	rejected := spec.Given(existing, v1.ExpenseRejected{
		ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "missing receipt",
		RejectedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	})
	rejected.When("exp-1", same, DecideSubmitExpense).ThenNoEvents()
}
