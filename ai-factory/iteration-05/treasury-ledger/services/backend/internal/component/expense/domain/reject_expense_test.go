package domain

import (
	"strings"
	"testing"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

func TestRejectExpenseRule16NotFound(t *testing.T) {
	spec := expenseSpec(t)
	cmd := RejectExpense{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "missing receipt", RejectedAt: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)}
	spec.When("exp-1", cmd, DecideRejectExpense).ThenErrorIs(ErrExpenseNotFound)
}

func TestRejectExpenseRule17SelfRejectionForbidden(t *testing.T) {
	spec := expenseSpec(t)
	cmd := RejectExpense{ExpenseID: "exp-1", ApproverID: "emp-1", Reason: "missing receipt", RejectedAt: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)}
	spec.Given(submittedEvent("exp-1", "emp-1")).When("exp-1", cmd, DecideRejectExpense).ThenErrorIs(ErrSelfRejectionForbidden)
}

func TestRejectExpenseRule18Reason(t *testing.T) {
	spec := expenseSpec(t)
	given := spec.Given(submittedEvent("exp-1", "emp-1"))
	rejectedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	blank := RejectExpense{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "  \n ", RejectedAt: rejectedAt}
	given.When("exp-1", blank, DecideRejectExpense).ThenErrorIs(ErrEmptyReason)

	exact200 := RejectExpense{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: strings.Repeat("r", 200), RejectedAt: rejectedAt}
	given.When("exp-1", exact200, DecideRejectExpense).Then(v1.ExpenseRejected{
		ExpenseID: "exp-1", ApproverID: "fin-1", Reason: exact200.Reason, RejectedAt: rejectedAt,
	})

	over200 := RejectExpense{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: strings.Repeat("r", 201), RejectedAt: rejectedAt}
	given.When("exp-1", over200, DecideRejectExpense).ThenErrorIs(ErrEmptyReason)

	trimmed := RejectExpense{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "  missing receipt  ", RejectedAt: rejectedAt}
	given.When("exp-1", trimmed, DecideRejectExpense).Then(v1.ExpenseRejected{
		ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "missing receipt", RejectedAt: rejectedAt,
	})
}

func TestRejectExpenseRule19Idempotent(t *testing.T) {
	spec := expenseSpec(t)
	rejectedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v1.ExpenseRejected{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "invalid", RejectedAt: rejectedAt},
	)
	cmd := RejectExpense{ExpenseID: "exp-1", ApproverID: "fin-2", Reason: "still invalid", RejectedAt: rejectedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideRejectExpense).ThenNoEvents()
}

func TestRejectExpenseRule20AlreadyApproved(t *testing.T) {
	spec := expenseSpec(t)
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v1.ExpenseApproved{
			ExpenseID: "exp-1", EmployeeID: "emp-1", ApproverID: "fin-1", Currency: "USD", TotalCents: 1_000, ApprovedAt: approvedAt,
		},
	)
	cmd := RejectExpense{ExpenseID: "exp-1", ApproverID: "fin-2", Reason: "too late", RejectedAt: approvedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideRejectExpense).ThenErrorIs(ErrExpenseAlreadyApproved)
}
