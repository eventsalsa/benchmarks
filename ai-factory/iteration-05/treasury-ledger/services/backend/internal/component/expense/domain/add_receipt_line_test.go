package domain

import (
	"strings"
	"testing"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

func lineEvent(id, lineID string) v1.ReceiptLineAdded {
	return v1.ReceiptLineAdded{
		ExpenseID:   id,
		LineID:      lineID,
		Merchant:    "Cafe",
		AmountCents: 250,
	}
}

func TestAddReceiptLineRule5NotFound(t *testing.T) {
	spec := expenseSpec(t)
	cmd := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: "Cafe", AmountCents: 250}
	spec.When("exp-1", cmd, DecideAddReceiptLine).ThenErrorIs(ErrExpenseNotFound)
}

func TestAddReceiptLineRule6NotPending(t *testing.T) {
	spec := expenseSpec(t)
	submitted := submittedEvent("exp-1", "emp-1")
	cmd := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: "Cafe", AmountCents: 250}

	approved := spec.Given(submitted, v1.ExpenseApproved{
		ExpenseID: "exp-1", EmployeeID: "emp-1", ApproverID: "fin-1", Currency: "USD", TotalCents: 1_000,
		ApprovedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	})
	approved.When("exp-1", cmd, DecideAddReceiptLine).ThenErrorIs(ErrExpenseNotPending)

	rejected := spec.Given(submitted, v1.ExpenseRejected{
		ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "invalid",
		RejectedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	})
	rejected.When("exp-1", cmd, DecideAddReceiptLine).ThenErrorIs(ErrExpenseNotPending)
}

func TestAddReceiptLineRule7WrongEmployee(t *testing.T) {
	spec := expenseSpec(t)
	cmd := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-2", LineID: "line-1", Merchant: "Cafe", AmountCents: 250}
	spec.Given(submittedEvent("exp-1", "emp-1")).When("exp-1", cmd, DecideAddReceiptLine).ThenErrorIs(ErrWrongEmployee)
}

func TestAddReceiptLineRule8AmountBounds(t *testing.T) {
	spec := expenseSpec(t)
	given := spec.Given(submittedEvent("exp-1", "emp-1"))

	zero := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-0", Merchant: "Cafe", AmountCents: 0}
	given.When("exp-1", zero, DecideAddReceiptLine).ThenErrorIs(ErrInvalidAmount)

	one := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: "Cafe", AmountCents: 1}
	given.When("exp-1", one, DecideAddReceiptLine).Then(lineEventWithAmount("exp-1", "line-1", 1))

	over := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-2", Merchant: "Cafe", AmountCents: 10_000_001}
	given.When("exp-1", over, DecideAddReceiptLine).ThenErrorIs(ErrInvalidAmount)

	maxAmount := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-3", Merchant: "Cafe", AmountCents: 10_000_000}
	given.When("exp-1", maxAmount, DecideAddReceiptLine).ThenErrorIs(ErrTotalExceedsLimit)
}

func lineEventWithAmount(expenseID, lineID string, amount int64) v1.ReceiptLineAdded {
	return v1.ReceiptLineAdded{ExpenseID: expenseID, LineID: lineID, Merchant: "Cafe", AmountCents: amount}
}

func TestAddReceiptLineRule9Merchant(t *testing.T) {
	spec := expenseSpec(t)
	given := spec.Given(submittedEvent("exp-1", "emp-1"))

	blank := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: " \t ", AmountCents: 250}
	given.When("exp-1", blank, DecideAddReceiptLine).ThenErrorIs(ErrEmptyMerchant)

	exact120 := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-2", Merchant: strings.Repeat("m", 120), AmountCents: 250}
	given.When("exp-1", exact120, DecideAddReceiptLine).Then(v1.ReceiptLineAdded{
		ExpenseID: "exp-1", LineID: "line-2", Merchant: exact120.Merchant, AmountCents: 250,
	})

	over120 := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-3", Merchant: strings.Repeat("m", 121), AmountCents: 250}
	given.When("exp-1", over120, DecideAddReceiptLine).ThenErrorIs(ErrEmptyMerchant)

	trimmed := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-4", Merchant: "  Cafe  ", AmountCents: 250}
	given.When("exp-1", trimmed, DecideAddReceiptLine).Then(lineEventWithAmount("exp-1", "line-4", 250))
}

func TestAddReceiptLineRule10LineIdempotencyAndConflict(t *testing.T) {
	spec := expenseSpec(t)
	given := spec.Given(submittedEvent("exp-1", "emp-1"), lineEvent("exp-1", "line-1"))

	same := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: "  Cafe ", AmountCents: 250}
	given.When("exp-1", same, DecideAddReceiptLine).ThenNoEvents()

	otherMerchant := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: "Bistro", AmountCents: 250}
	given.When("exp-1", otherMerchant, DecideAddReceiptLine).ThenErrorIs(ErrDuplicateLineConflict)

	otherAmount := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: "Cafe", AmountCents: 251}
	given.When("exp-1", otherAmount, DecideAddReceiptLine).ThenErrorIs(ErrDuplicateLineConflict)
}

func TestAddReceiptLineRule11TotalLimit(t *testing.T) {
	spec := expenseSpec(t)

	atLimitBase := submittedEvent("exp-1", "emp-1")
	atLimitBase.TotalCents = 9_999_999
	givenAtLimit := spec.Given(atLimitBase)
	exact := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-1", Merchant: "Cafe", AmountCents: 1}
	givenAtLimit.When("exp-1", exact, DecideAddReceiptLine).ThenState(func(state State) {
		if state.TotalCents != 10_000_000 {
			t.Fatalf("total_cents = %d, want 10000000", state.TotalCents)
		}
	})

	overBase := submittedEvent("exp-1", "emp-1")
	overBase.TotalCents = 10_000_000
	over := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-2", Merchant: "Cafe", AmountCents: 1}
	spec.Given(overBase).When("exp-1", over, DecideAddReceiptLine).ThenErrorIs(ErrTotalExceedsLimit)

	midBase := submittedEvent("exp-1", "emp-1")
	midBase.TotalCents = 5_000_000
	midOver := AddReceiptLine{ExpenseID: "exp-1", EmployeeID: "emp-1", LineID: "line-3", Merchant: "Cafe", AmountCents: 5_000_001}
	spec.Given(midBase).When("exp-1", midOver, DecideAddReceiptLine).ThenErrorIs(ErrTotalExceedsLimit)
}
