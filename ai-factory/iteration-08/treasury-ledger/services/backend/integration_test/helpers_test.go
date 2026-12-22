//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"eventsalsa.dev/choreo"

	expensesqueries "treasury-ledger/backend/internal/component/expenses/public/queries"
	payoutsqueries "treasury-ledger/backend/internal/component/payouts/public/queries"
)

type httpResult struct {
	Status int
	Body   []byte
}

func (r httpResult) decode(t *testing.T, target any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, target); err != nil {
		t.Fatalf("decode response (%d) %q: %v", r.Status, string(r.Body), err)
	}
}

func (e *testEnv) doJSON(t *testing.T, ctx context.Context, method, path, token string, payload any) httpResult {
	t.Helper()
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request payload: %v", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, e.httpServer.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if flowKey := choreo.FlowKeyFromContext(ctx); flowKey != "" {
		req.Header.Set(flowHeader, flowKey)
	}
	resp, err := e.httpClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return httpResult{Status: resp.StatusCode, Body: respBody}
}

func (e *testEnv) doWebhookRaw(t *testing.T, ctx context.Context, body []byte, signature *string) httpResult {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.httpServer.URL+testWebhookPath, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("create webhook request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if signature != nil {
		req.Header.Set("X-Bank-Signature", *signature)
	}
	if flowKey := choreo.FlowKeyFromContext(ctx); flowKey != "" {
		req.Header.Set(flowHeader, flowKey)
	}
	resp, err := e.httpClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", testWebhookPath, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read webhook response body: %v", err)
	}
	return httpResult{Status: resp.StatusCode, Body: respBody}
}

func (e *testEnv) doSignedWebhook(t *testing.T, ctx context.Context, payload map[string]any) httpResult {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}
	sig := signBankWebhook(testWebhookSecret, body)
	return e.doWebhookRaw(t, ctx, body, &sig)
}

func requireStatus(t *testing.T, res httpResult, want int) {
	t.Helper()
	if res.Status != want {
		t.Fatalf("status = %d, want %d; body = %s", res.Status, want, string(res.Body))
	}
}

func (e *testEnv) expenseSummary(t *testing.T, expenseID string) expensesqueries.ExpenseSummary {
	t.Helper()
	res := e.doJSON(t, context.Background(), http.MethodGet, "/api/v1/expenses/"+expenseID, tokenEmployee, nil)
	requireStatus(t, res, http.StatusOK)
	var summary expensesqueries.ExpenseSummary
	res.decode(t, &summary)
	return summary
}

func (e *testEnv) payoutLedger(t *testing.T, payoutID string) (payoutsqueries.PayoutLedgerEntry, int) {
	t.Helper()
	res := e.doJSON(t, context.Background(), http.MethodGet, "/api/v1/payouts/"+payoutID, tokenFinanceOps, nil)
	if res.Status != http.StatusOK {
		return payoutsqueries.PayoutLedgerEntry{}, res.Status
	}
	var entry payoutsqueries.PayoutLedgerEntry
	res.decode(t, &entry)
	return entry, res.Status
}

func (e *testEnv) waitFor(t *testing.T, description string, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if predicate() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (e *testEnv) eventCount(t *testing.T, schema, eventType, streamID string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s.events WHERE event_type = $1 AND stream_id = $2`, schema)
	if err := testPool.QueryRow(ctx, query, eventType, streamID).Scan(&count); err != nil {
		t.Fatalf("count %s events: %v", schema, err)
	}
	return count
}

func (e *testEnv) streamEventCount(t *testing.T, schema, streamID string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s.events WHERE stream_id = $1`, schema)
	if err := testPool.QueryRow(ctx, query, streamID).Scan(&count); err != nil {
		t.Fatalf("count %s stream events: %v", schema, err)
	}
	return count
}

func (e *testEnv) queryInt(t *testing.T, sql string, args ...any) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	if err := testPool.QueryRow(ctx, sql, args...).Scan(&count); err != nil {
		t.Fatalf("query count %q: %v", sql, err)
	}
	return count
}

func (e *testEnv) recorderNodeCount() int {
	return len(testRecorder.RawNodes())
}

func (e *testEnv) submitExpenseHTTP(
	t *testing.T,
	ctx context.Context,
	token, expenseID, submitterID string,
	amountCents int64,
	description string,
) expensesqueries.ExpenseSummary {
	t.Helper()
	res := e.doJSON(t, ctx, http.MethodPost, "/api/v1/expenses", token, map[string]any{
		"expense_id":   expenseID,
		"submitter_id": submitterID,
		"amount_cents": amountCents,
		"description":  description,
	})
	requireStatus(t, res, http.StatusCreated)
	var summary expensesqueries.ExpenseSummary
	res.decode(t, &summary)
	return summary
}

func (e *testEnv) attachReceiptHTTP(
	t *testing.T,
	ctx context.Context,
	token, expenseID, receiptID, storageURI string,
) expensesqueries.ExpenseSummary {
	t.Helper()
	res := e.doJSON(t, ctx, http.MethodPost, "/api/v1/expenses/"+expenseID+"/receipts", token, map[string]any{
		"receipt_id":  receiptID,
		"storage_uri": storageURI,
	})
	requireStatus(t, res, http.StatusOK)
	var summary expensesqueries.ExpenseSummary
	res.decode(t, &summary)
	return summary
}

func (e *testEnv) approveExpenseHTTP(
	t *testing.T,
	ctx context.Context,
	token, expenseID, approverID string,
) expensesqueries.ExpenseSummary {
	t.Helper()
	res := e.doJSON(t, ctx, http.MethodPost, "/api/v1/expenses/"+expenseID+"/approve", token, map[string]any{
		"approver_id": approverID,
	})
	requireStatus(t, res, http.StatusOK)
	var summary expensesqueries.ExpenseSummary
	res.decode(t, &summary)
	return summary
}

func (e *testEnv) rejectExpenseHTTP(
	t *testing.T,
	ctx context.Context,
	token, expenseID, approverID, reason string,
) expensesqueries.ExpenseSummary {
	t.Helper()
	res := e.doJSON(t, ctx, http.MethodPost, "/api/v1/expenses/"+expenseID+"/reject", token, map[string]any{
		"approver_id": approverID,
		"reason":      reason,
	})
	requireStatus(t, res, http.StatusOK)
	var summary expensesqueries.ExpenseSummary
	res.decode(t, &summary)
	return summary
}

func (e *testEnv) retryPayoutHTTP(
	t *testing.T,
	ctx context.Context,
	token, payoutID string,
) httpResult {
	t.Helper()
	return e.doJSON(t, ctx, http.MethodPost, "/api/v1/payouts/"+payoutID+"/retry", token, map[string]any{})
}

func bankWebhookPayload(payoutID, externalRef, status, failureCode, reason string) map[string]any {
	return map[string]any{
		"payout_id":    payoutID,
		"external_ref": externalRef,
		"status":       status,
		"failure_code": failureCode,
		"reason":       reason,
		"occurred_at":  "2026-01-01T10:00:00Z",
	}
}

func (e *testEnv) waitForLedger(
	t *testing.T,
	payoutID, wantStatus string,
	wantRetry int64,
	wantAudit bool,
) payoutsqueries.PayoutLedgerEntry {
	t.Helper()
	var matched payoutsqueries.PayoutLedgerEntry
	e.waitFor(t, "payout "+payoutID+" ledger status "+wantStatus, func() bool {
		entry, status := e.payoutLedger(t, payoutID)
		if status != http.StatusOK {
			return false
		}
		if entry.Status != wantStatus {
			return false
		}
		if wantRetry >= 0 && entry.RetryCount != wantRetry {
			return false
		}
		if wantAudit && entry.AuditID == "" {
			return false
		}
		matched = entry
		return true
	})
	return matched
}

func (e *testEnv) seedApprovedPayoutUntraced(
	t *testing.T,
	expenseID string,
	amountCents int64,
	bankStatus int,
) string {
	t.Helper()
	ctx := context.Background()
	e.bankStub.setStatus(bankStatus)

	summary := e.submitExpenseHTTP(t, ctx, tokenEmployee, expenseID, userEmp1, amountCents, "seeded payout")
	if summary.Status != "submitted" {
		t.Fatalf("submitted expense status = %q, want submitted", summary.Status)
	}
	if amountCents > 10000 {
		e.attachReceiptHTTP(t, ctx, tokenEmployee, expenseID, "rcpt-"+expenseID, "s3://receipts/"+expenseID+".pdf")
	}
	approved := e.approveExpenseHTTP(t, ctx, tokenManager, expenseID, userMgr1)
	if approved.Status != "approved" {
		t.Fatalf("approved expense status = %q, want approved", approved.Status)
	}

	payoutID := "payout-" + expenseID
	e.waitFor(t, "bank request for "+payoutID, func() bool {
		return e.bankStub.requestCountFor(payoutID) > 0
	})
	return payoutID
}

func (e *testEnv) seedSubmittedPayoutUntraced(t *testing.T, expenseID string, amountCents int64) string {
	t.Helper()
	payoutID := e.seedApprovedPayoutUntraced(t, expenseID, amountCents, http.StatusOK)
	e.waitForLedger(t, payoutID, "submitted", 0, true)
	return payoutID
}

func (e *testEnv) seedSettledPayoutUntraced(t *testing.T, expenseID string, amountCents int64) string {
	t.Helper()
	payoutID := e.seedSubmittedPayoutUntraced(t, expenseID, amountCents)
	res := e.doSignedWebhook(t, context.Background(), bankWebhookPayload(payoutID, "ext-"+payoutID, "settled", "", ""))
	requireStatus(t, res, http.StatusOK)
	e.waitForLedger(t, payoutID, "settled", 0, true)
	return payoutID
}

func (e *testEnv) seedRetryingPayoutUntraced(t *testing.T, expenseID string, amountCents int64) string {
	t.Helper()
	payoutID := e.seedApprovedPayoutUntraced(t, expenseID, amountCents, http.StatusUnprocessableEntity)
	e.waitForLedger(t, payoutID, "retrying", 1, true)
	return payoutID
}
