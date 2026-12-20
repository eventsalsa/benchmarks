//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"

	"eventsalsa.dev/choreo"
)

func TestExpenseRejectWithLinesScenario(t *testing.T) {
	app := newTestApp(t, true, nil)
	employeeID := newUUID(t)
	approverID := newUUID(t)
	expenseID := newUUID(t)
	flowCtx := choreo.WithFlowKey(context.Background(), "expense-reject-with-lines")

	status, _ := app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 5000,
		"description": "Team offsite",
	})
	if status != http.StatusOK {
		t.Fatalf("submit expense status = %d, want 200", status)
	}

	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/lines", employeeID, "Employee", map[string]any{
		"line_id":      newUUID(t),
		"merchant":     "Hotel",
		"amount_cents": 2500,
	})
	if status != http.StatusOK {
		t.Fatalf("add receipt line status = %d, want 200", status)
	}

	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/reject", approverID, "FinanceApprover", map[string]any{
		"reason": "Missing receipt",
	})
	if status != http.StatusOK {
		t.Fatalf("reject expense status = %d, want 200", status)
	}

	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/lines", employeeID, "Employee", map[string]any{
		"line_id":      newUUID(t),
		"merchant":     "Taxi",
		"amount_cents": 900,
	})
	if status != http.StatusConflict {
		t.Fatalf("add receipt line after rejection status = %d, want 409", status)
	}

	summary := app.waitForExpense(expenseID, employeeID, "Employee", "rejected")
	if summary.RejectionReason != "Missing receipt" {
		t.Fatalf("rejection reason = %q, want %q", summary.RejectionReason, "Missing receipt")
	}
	if summary.TotalCents != 7500 {
		t.Fatalf("summary total_cents = %d, want 7500", summary.TotalCents)
	}
}

func TestExpenseDuplicateSubmitNoopScenario(t *testing.T) {
	app := newTestApp(t, true, nil)
	employeeID := newUUID(t)
	expenseID := newUUID(t)
	flowCtx := choreo.WithFlowKey(context.Background(), "expense-duplicate-submit-noop")
	payload := map[string]any{
		"expense_id":  expenseID,
		"currency":    "EUR",
		"total_cents": 2500,
		"description": "Client lunch",
	}

	status, _ := app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", payload)
	if status != http.StatusOK {
		t.Fatalf("first submit status = %d, want 200", status)
	}
	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", payload)
	if status != http.StatusOK {
		t.Fatalf("duplicate submit status = %d, want 200", status)
	}

	if events := streamEventCount(t, "expense", expenseID); events != 1 {
		t.Fatalf("expense event count = %d, want 1", events)
	}
	summary := app.waitForExpense(expenseID, employeeID, "Employee", "pending")
	if summary.Version != 1 {
		t.Fatalf("summary version = %d, want 1", summary.Version)
	}
}

func TestExpenseInvalidRejectedScenario(t *testing.T) {
	app := newTestApp(t, true, nil)
	employeeID := newUUID(t)
	expenseID := newUUID(t)
	flowCtx := choreo.WithFlowKey(context.Background(), "expense-invalid-rejected")

	status, _ := app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 0,
		"description": "Invalid amount",
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid submit status = %d, want 422", status)
	}
	if events := streamEventCount(t, "expense", expenseID); events != 0 {
		t.Fatalf("expense event count = %d, want 0", events)
	}
}

func TestExpenseSelfApprovalRejectedScenario(t *testing.T) {
	app := newTestApp(t, true, nil)
	employeeID := newUUID(t)
	expenseID := newUUID(t)
	flowCtx := choreo.WithFlowKey(context.Background(), "expense-self-approval-rejected")

	status, _ := app.do(flowCtx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "GBP",
		"total_cents": 3200,
		"description": "Self approval attempt",
	})
	if status != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", status)
	}
	status, _ = app.do(flowCtx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", employeeID, "FinanceApprover", nil)
	if status != http.StatusForbidden {
		t.Fatalf("self approval status = %d, want 403", status)
	}
	if events := streamEventCount(t, "expense", expenseID); events != 1 {
		t.Fatalf("expense event count = %d, want 1", events)
	}
}
