//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

func TestProbeBoundaryHTTPChecks(t *testing.T) {
	resetDB(t)
	app := startUntracedApp(t, false, "", nil)
	client := newAPIClient(startHTTPServer(t, app, ""))

	status, body := client.do(t, http.MethodPost, "/expenses", rest.RoleEmployee, "emp-1",
		[]byte(`{"expense_id":"exp-malformed"`))
	requireStatus(t, "malformed json", status, http.StatusBadRequest, body)
	if len(body) == 0 {
		t.Fatal("malformed json error body is empty")
	}

	status, body = client.do(t, http.MethodPost, "/expenses", rest.RoleEmployee, "emp-1", map[string]any{
		"expense_id":   "",
		"employee_id":  "emp-1",
		"amount_cents": 100,
		"currency":     "USD",
		"description":  "probe",
	})
	requireStatus(t, "empty expense_id", status, http.StatusBadRequest, body)
	if !strings.Contains(string(body), "invalid expense id") {
		t.Fatalf("empty expense_id body = %q, want invalid expense id", string(body))
	}

	expenseID := "exp-boundary-1"
	requireStatus(t, "submit", client.submitExpense(t, expenseID, "emp-1", 2500, "USD", "Boundary"),
		http.StatusNoContent, nil)
	status, body = client.do(t, http.MethodPost, "/expenses/"+expenseID+"/receipts",
		rest.RoleEmployee, "emp-2", map[string]any{"receipt_id": "rcpt-1", "filename": "a.pdf"})
	requireStatus(t, "attach wrong employee", status, http.StatusConflict, body)
	if !strings.Contains(string(body), "wrong employee") {
		t.Fatalf("attach wrong employee body = %q, want wrong employee", string(body))
	}
	if events := queryCount(t,
		`SELECT count(*) FROM expenses.events WHERE stream_id = $1`, expenseID); events != 1 {
		t.Fatalf("expense events = %d, want 1 (submit only)", events)
	}

	status, body = client.do(t, http.MethodPost, "/payouts/payout-missing/retry",
		rest.RoleFinanceOperator, "fin-1", map[string]any{})
	requireStatus(t, "retry missing payout", status, http.StatusNotFound, body)
	if !strings.Contains(string(body), "payout not found") {
		t.Fatalf("retry missing payout body = %q, want payout not found", string(body))
	}
}
