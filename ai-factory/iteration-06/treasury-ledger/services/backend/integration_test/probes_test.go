//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

func TestProbeAuthHeadersAndRoles(t *testing.T) {
	resetDB(t)
	app := startUntracedApp(t, false, "", nil)
	client := newAPIClient(startHTTPServer(t, app, ""))
	validBody := map[string]any{
		"expense_id": "exp-1", "employee_id": "emp-1",
		"amount_cents": 100, "currency": "USD", "description": "probe",
	}

	status, body := client.do(t, http.MethodPost, "/expenses", "", "", validBody)
	requireStatus(t, "missing headers", status, http.StatusUnauthorized, body)
	if !strings.Contains(string(body), "missing actor authentication headers") {
		t.Fatalf("missing headers body = %q", string(body))
	}

	status, body = client.do(t, http.MethodPost, "/expenses", "UnknownRole", "usr-1", validBody)
	requireStatus(t, "unknown role", status, http.StatusForbidden, body)
	if !strings.Contains(string(body), "unknown actor role") {
		t.Fatalf("unknown role body = %q", string(body))
	}

	status, body = client.do(t, http.MethodPost, "/expenses", rest.RoleApprover, "mgr-1", validBody)
	requireStatus(t, "wrong role submit", status, http.StatusForbidden, body)
	status, body = client.do(t, http.MethodPost, "/expenses/exp-1/approve", rest.RoleEmployee, "emp-1", map[string]any{})
	requireStatus(t, "wrong role approve", status, http.StatusForbidden, body)
	status, body = client.do(t, http.MethodPost, "/payouts/pay-1/retry", rest.RoleApprover, "mgr-1", map[string]any{})
	requireStatus(t, "wrong role retry", status, http.StatusForbidden, body)

	spoofed := map[string]any{
		"expense_id": "exp-spoof", "employee_id": "emp-2",
		"amount_cents": 100, "currency": "USD", "description": "probe",
	}
	status, body = client.do(t, http.MethodPost, "/expenses", rest.RoleEmployee, "emp-1", spoofed)
	requireStatus(t, "spoofed employee_id", status, http.StatusForbidden, body)
	if !strings.Contains(string(body), "employee_id must match authenticated actor") {
		t.Fatalf("spoofed employee_id body = %q", string(body))
	}
	if events := queryCount(t, `SELECT count(*) FROM expenses.events`); events != 0 {
		t.Fatalf("expense events after refused requests = %d, want 0", events)
	}
}

func TestProbeInvalidPayloadRefusals(t *testing.T) {
	resetDB(t)
	app := startUntracedApp(t, false, "", nil)
	client := newAPIClient(startHTTPServer(t, app, ""))
	cases := []struct {
		name        string
		amount      int64
		currency    string
		description string
		want        string
	}{
		{"negative amount", -100, "USD", "probe", "amount must be positive"},
		{"zero amount", 0, "USD", "probe", "amount must be positive"},
		{"unsupported currency", 100, "JPY", "probe", "unsupported currency"},
		{"blank description", 100, "USD", "   ", "description required"},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := client.do(t, http.MethodPost, "/expenses",
				rest.RoleEmployee, "emp-1", map[string]any{
					"expense_id":   fmt.Sprintf("exp-invalid-%d", i),
					"employee_id":  "emp-1",
					"amount_cents": tc.amount,
					"currency":     tc.currency,
					"description":  tc.description,
				})
			requireStatus(t, tc.name, status, http.StatusBadRequest, body)
			if !strings.Contains(string(body), tc.want) {
				t.Fatalf("body = %q, want %q", string(body), tc.want)
			}
		})
	}
	if events := queryCount(t, `SELECT count(*) FROM expenses.events`); events != 0 {
		t.Fatalf("expense events = %d, want 0", events)
	}
}

func TestProbeSnapshotTailReplay(t *testing.T) {
	resetDB(t)
	app := startUntracedApp(t, false, "", nil)
	client := newAPIClient(startHTTPServer(t, app, ""))

	expenseID := "exp-tail-1"
	requireStatus(t, "submit", client.submitExpense(t, expenseID, "emp-1", 6400, "USD", "Tail replay"),
		http.StatusNoContent, nil)
	for i := 1; i <= 4; i++ {
		requireStatus(t, fmt.Sprintf("attach %d", i),
			client.attachReceipt(t, expenseID, "emp-1",
				fmt.Sprintf("rcpt-%d", i), fmt.Sprintf("receipt-%d.pdf", i)),
			http.StatusNoContent, nil)
	}
	requireStatus(t, "approve", client.approveExpense(t, expenseID, "mgr-1"),
		http.StatusNoContent, nil)
	assertExpenseSnapshotTailReplay(t, expenseID)
}
