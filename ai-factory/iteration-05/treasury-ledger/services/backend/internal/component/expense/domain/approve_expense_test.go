package domain

import (
	"testing"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
)

func TestApproveExpenseRule12NotFound(t *testing.T) {
	spec := expenseSpec(t)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-1", ApprovedAt: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)}
	spec.When("exp-1", cmd, DecideApproveExpense).ThenErrorIs(ErrExpenseNotFound)
}

func TestApproveExpenseRule13SelfApprovalForbidden(t *testing.T) {
	spec := expenseSpec(t)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "emp-1", ApprovedAt: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)}
	spec.Given(submittedEvent("exp-1", "emp-1")).When("exp-1", cmd, DecideApproveExpense).ThenErrorIs(ErrSelfApprovalForbidden)
}

func TestApproveExpenseRule14Idempotent(t *testing.T) {
	spec := expenseSpec(t)
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v1.ExpenseApproved{
			ExpenseID: "exp-1", EmployeeID: "emp-1", ApproverID: "fin-1", Currency: "USD", TotalCents: 1_000, ApprovedAt: approvedAt,
		},
	)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-2", ApprovedAt: approvedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideApproveExpense).ThenNoEvents()
}

func TestApproveExpenseRule15AlreadyRejected(t *testing.T) {
	spec := expenseSpec(t)
	rejectedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v1.ExpenseRejected{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "invalid", RejectedAt: rejectedAt},
	)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-2", ApprovedAt: rejectedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideApproveExpense).ThenErrorIs(ErrExpenseAlreadyRejected)
}

func TestApproveExpenseCarriesCompleteContractFields(t *testing.T) {
	spec := expenseSpec(t)
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		lineEvent("exp-1", "line-1"),
	)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-1", ApprovedAt: approvedAt}
	given.When("exp-1", cmd, DecideApproveExpense).Then(v1.ExpenseApproved{
		ExpenseID:  "exp-1",
		EmployeeID: "emp-1",
		ApproverID: "fin-1",
		Currency:   "USD",
		TotalCents: 1_250,
		ApprovedAt: approvedAt,
	})
}
