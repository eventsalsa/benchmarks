package domain

import (
	"strings"
	"testing"
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v2"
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

func TestApproveExpenseRule14CostCenterValidation(t *testing.T) {
	spec := expenseSpec(t)
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	base := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-1", ApprovedAt: approvedAt}
	given := spec.Given(submittedEvent("exp-1", "emp-1"))

	invalid := []string{"", "   ", strings.Repeat("C", 65)}
	for _, costCenter := range invalid {
		cmd := base
		cmd.CostCenter = costCenter
		given.When("exp-1", cmd, DecideApproveExpense).ThenErrorIs(ErrInvalidCostCenter)
	}

	valid := []string{"A", strings.Repeat("C", 64)}
	for _, costCenter := range valid {
		cmd := base
		cmd.CostCenter = costCenter
		given.When("exp-1", cmd, DecideApproveExpense).Then(v2.ExpenseApproved{
			ExpenseID:  "exp-1",
			EmployeeID: "emp-1",
			ApproverID: "fin-1",
			Currency:   "USD",
			TotalCents: 1_000,
			CostCenter: costCenter,
			ApprovedAt: approvedAt,
		})
	}
}

func TestApproveExpenseRule14ValidationPrecedesNoopAndRejected(t *testing.T) {
	spec := expenseSpec(t)
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	approved := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v1.ExpenseApproved{
			ExpenseID: "exp-1", EmployeeID: "emp-1", ApproverID: "fin-1", Currency: "USD", TotalCents: 1_000, ApprovedAt: approvedAt,
		},
	)
	approved.When("exp-1", ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-2", ApprovedAt: approvedAt.Add(time.Hour)}, DecideApproveExpense).ThenErrorIs(ErrInvalidCostCenter)

	rejectedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	rejected := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v1.ExpenseRejected{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "invalid", RejectedAt: rejectedAt},
	)
	rejected.When("exp-1", ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-2", ApprovedAt: rejectedAt.Add(time.Hour)}, DecideApproveExpense).ThenErrorIs(ErrInvalidCostCenter)
}

func TestApproveExpenseRule15Idempotent(t *testing.T) {
	spec := expenseSpec(t)
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v2.ExpenseApproved{
			ExpenseID: "exp-1", EmployeeID: "emp-1", ApproverID: "fin-1", Currency: "USD", TotalCents: 1_000, CostCenter: "CC-100", ApprovedAt: approvedAt,
		},
	)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-2", CostCenter: "CC-200", ApprovedAt: approvedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideApproveExpense).ThenNoEvents()
}

func TestApproveExpenseRule16AlreadyRejected(t *testing.T) {
	spec := expenseSpec(t)
	rejectedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		v1.ExpenseRejected{ExpenseID: "exp-1", ApproverID: "fin-1", Reason: "invalid", RejectedAt: rejectedAt},
	)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-2", CostCenter: "CC-100", ApprovedAt: rejectedAt.Add(time.Hour)}
	given.When("exp-1", cmd, DecideApproveExpense).ThenErrorIs(ErrExpenseAlreadyRejected)
}

func TestApproveExpenseCarriesCompleteContractFields(t *testing.T) {
	spec := expenseSpec(t)
	approvedAt := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	given := spec.Given(
		submittedEvent("exp-1", "emp-1"),
		lineEvent("exp-1", "line-1"),
	)
	cmd := ApproveExpense{ExpenseID: "exp-1", ApproverID: "fin-1", CostCenter: " CC-ENG-100 ", ApprovedAt: approvedAt}
	given.When("exp-1", cmd, DecideApproveExpense).Then(v2.ExpenseApproved{
		ExpenseID:  "exp-1",
		EmployeeID: "emp-1",
		ApproverID: "fin-1",
		Currency:   "USD",
		TotalCents: 1_250,
		CostCenter: "CC-ENG-100",
		ApprovedAt: approvedAt,
	})
}
