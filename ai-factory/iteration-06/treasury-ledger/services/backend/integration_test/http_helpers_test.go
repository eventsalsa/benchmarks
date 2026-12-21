//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

type apiClient struct {
	baseURL string
	client  *http.Client
}

func newAPIClient(srv *httptest.Server) *apiClient {
	return &apiClient{baseURL: srv.URL, client: srv.Client()}
}

func (c *apiClient) do(
	t *testing.T,
	method, path, role, actorID string,
	payload any,
) (int, []byte) {
	t.Helper()
	var body io.Reader
	switch v := payload.(type) {
	case nil:
	case []byte:
		body = bytes.NewReader(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal request payload: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.baseURL+path, body)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if role != "" {
		req.Header.Set("X-Actor-Role", role)
	}
	if actorID != "" {
		req.Header.Set("X-Actor-ID", actorID)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func (c *apiClient) doRaw(
	method, path, role, actorID string,
	payload any,
) (int, []byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequest(method, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Actor-Role", role)
	req.Header.Set("X-Actor-ID", actorID)
	resp, err := c.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body, nil
}

func (c *apiClient) submitExpense(
	t *testing.T, expenseID, employeeID string, amount int64, currency, description string,
) int {
	t.Helper()
	status, _ := c.do(t, http.MethodPost, "/expenses", rest.RoleEmployee, employeeID, map[string]any{
		"expense_id":   expenseID,
		"employee_id":  employeeID,
		"amount_cents": amount,
		"currency":     currency,
		"description":  description,
	})
	return status
}

func (c *apiClient) attachReceipt(t *testing.T, expenseID, employeeID, receiptID, filename string) int {
	t.Helper()
	status, _ := c.do(t, http.MethodPost, "/expenses/"+expenseID+"/receipts",
		rest.RoleEmployee, employeeID, map[string]any{
			"receipt_id": receiptID,
			"filename":   filename,
		})
	return status
}

func (c *apiClient) approveExpense(t *testing.T, expenseID, approverID string) int {
	t.Helper()
	return c.approveExpenseWithCostCenter(t, expenseID, approverID, "")
}

func (c *apiClient) approveExpenseWithCostCenter(
	t *testing.T, expenseID, approverID, costCenter string,
) int {
	t.Helper()
	payload := map[string]any{}
	if costCenter != "" {
		payload["cost_center"] = costCenter
	}
	status, _ := c.do(t, http.MethodPost, "/expenses/"+expenseID+"/approve",
		rest.RoleApprover, approverID, payload)
	return status
}

func (c *apiClient) rejectExpense(t *testing.T, expenseID, approverID, reason string) int {
	t.Helper()
	status, _ := c.do(t, http.MethodPost, "/expenses/"+expenseID+"/reject",
		rest.RoleApprover, approverID, map[string]any{"reason": reason})
	return status
}

func (c *apiClient) retryPayout(t *testing.T, payoutID, financeOperatorID string) int {
	t.Helper()
	status, _ := c.do(t, http.MethodPost, "/payouts/"+payoutID+"/retry",
		rest.RoleFinanceOperator, financeOperatorID, map[string]any{})
	return status
}

func requireStatus(t *testing.T, label string, got, want int, body []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("%s status = %d, want %d (body: %s)", label, got, want, string(body))
	}
}
