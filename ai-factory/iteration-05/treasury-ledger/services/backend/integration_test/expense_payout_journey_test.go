//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"

	"eventsalsa.dev/choreo"
)

func TestExpensePayoutHappyScenario(t *testing.T) {
	app := newTestApp(t, true, nil)
	employeeID := newUUID(t)
	approverID := newUUID(t)
	expenseID := newUUID(t)
	flowCtx := choreo.WithFlowKey(context.Background(), "expense-payout-happy")

	status, _ := app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 4000,
		"description": "Client visit",
	})
	if status != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", status)
	}

	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/lines", employeeID, "Employee", map[string]any{
		"line_id":      newUUID(t),
		"merchant":     "Airline",
		"amount_cents": 1500,
	})
	if status != http.StatusOK {
		t.Fatalf("add line status = %d, want 200", status)
	}

	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", map[string]any{
		"cost_center": "CC-ENG-100",
	})
	if status != http.StatusOK {
		t.Fatalf("approve status = %d, want 200", status)
	}

	reimbursement := app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")
	if reimbursement.CostCenter != "CC-ENG-100" {
		t.Fatalf("reimbursement cost_center = %q, want CC-ENG-100", reimbursement.CostCenter)
	}
	expense := app.waitForExpense(expenseID, employeeID, "Employee", "approved")
	if expense.CostCenter != "CC-ENG-100" {
		t.Fatalf("expense cost_center = %q, want CC-ENG-100", expense.CostCenter)
	}
	if reimbursement.ExpenseID != expenseID {
		t.Fatalf("reimbursement expense_id = %q, want %q", reimbursement.ExpenseID, expenseID)
	}
	if reimbursement.AmountCents != 5500 {
		t.Fatalf("reimbursement amount_cents = %d, want 5500", reimbursement.AmountCents)
	}
	if reimbursement.Currency != "USD" {
		t.Fatalf("reimbursement currency = %q, want USD", reimbursement.Currency)
	}
	if reimbursement.BankReference != "BANK-TEST-REF" {
		t.Fatalf("reimbursement bank_reference = %q, want BANK-TEST-REF", reimbursement.BankReference)
	}
	if reimbursement.Version != 2 {
		t.Fatalf("reimbursement version = %d, want 2", reimbursement.Version)
	}

	calls := app.bank.callSnapshot()
	if len(calls) != 1 {
		t.Fatalf("bank calls = %d, want 1", len(calls))
	}
	if calls[0].Method != http.MethodPost || calls[0].Path != "/payouts" {
		t.Fatalf("bank call = %s %s, want POST /payouts", calls[0].Method, calls[0].Path)
	}
	if calls[0].IdempotencyKey != expenseID {
		t.Fatalf("bank idempotency key = %q, want %q", calls[0].IdempotencyKey, expenseID)
	}
}

func TestExpensePayoutDuplicateApproveNoopScenario(t *testing.T) {
	app := newTestApp(t, true, nil)
	employeeID := newUUID(t)
	approverID := newUUID(t)
	expenseID := newUUID(t)
	flowCtx := choreo.WithFlowKey(context.Background(), "expense-payout-duplicate-approve-noop")

	status, _ := app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 2000,
		"description": "Duplicate approve",
	})
	if status != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", status)
	}

	approveBody := map[string]any{"cost_center": "CC-ENG-100"}
	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", approveBody)
	if status != http.StatusOK {
		t.Fatalf("first approve status = %d, want 200", status)
	}
	reimbursement := app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")
	if reimbursement.CostCenter != "CC-ENG-100" {
		t.Fatalf("reimbursement cost_center = %q, want CC-ENG-100", reimbursement.CostCenter)
	}

	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", approveBody)
	if status != http.StatusOK {
		t.Fatalf("duplicate approve status = %d, want 200", status)
	}

	if events := streamEventCount(t, "expense", expenseID); events != 2 {
		t.Fatalf("expense event count = %d, want 2", events)
	}
	if events := streamEventCount(t, "reimbursement", expenseID); events != 2 {
		t.Fatalf("reimbursement event count = %d, want 2", events)
	}
	if calls := app.bank.callSnapshot(); len(calls) != 1 {
		t.Fatalf("bank calls = %d, want 1", len(calls))
	}
	expense := app.waitForExpense(expenseID, employeeID, "Employee", "approved")
	if expense.Status != "approved" {
		t.Fatalf("expense status = %q, want approved", expense.Status)
	}
	if expense.CostCenter != "CC-ENG-100" {
		t.Fatalf("expense cost_center = %q, want CC-ENG-100", expense.CostCenter)
	}
}

func TestExpensePayoutDeclinedScenario(t *testing.T) {
	app := newTestApp(t, true, func(_ int, _ *http.Request) (int, string) {
		return http.StatusUnprocessableEntity, `{"reason":"insufficient funds"}`
	})
	employeeID := newUUID(t)
	approverID := newUUID(t)
	expenseID := newUUID(t)
	flowCtx := choreo.WithFlowKey(context.Background(), "expense-payout-declined")

	status, _ := app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 3000,
		"description": "Declined payout",
	})
	if status != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", status)
	}

	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", map[string]any{
		"cost_center": "CC-ENG-100",
	})
	if status != http.StatusOK {
		t.Fatalf("approve status = %d, want 200", status)
	}

	reimbursement := app.waitForReimbursement(expenseID, employeeID, "Employee", "failed")
	if reimbursement.CostCenter != "CC-ENG-100" {
		t.Fatalf("reimbursement cost_center = %q, want CC-ENG-100", reimbursement.CostCenter)
	}
	if reimbursement.FailureReason != "insufficient funds" {
		t.Fatalf("failure_reason = %q, want %q", reimbursement.FailureReason, "insufficient funds")
	}
	if reimbursement.BankReference != "" {
		t.Fatalf("bank_reference = %q, want empty", reimbursement.BankReference)
	}
	if reimbursement.Version != 2 {
		t.Fatalf("reimbursement version = %d, want 2", reimbursement.Version)
	}
	if calls := app.bank.callSnapshot(); len(calls) != 1 {
		t.Fatalf("bank calls = %d, want 1", len(calls))
	}
	expense := app.waitForExpense(expenseID, employeeID, "Employee", "approved")
	if expense.Status != "approved" {
		t.Fatalf("expense status = %q, want approved", expense.Status)
	}
	if expense.CostCenter != "CC-ENG-100" {
		t.Fatalf("expense cost_center = %q, want CC-ENG-100", expense.CostCenter)
	}
}
