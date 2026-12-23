//go:build integration

package integration_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func (e *testEnv) createTransfer(token string, amount int64) (int, transferSummaryDTO, []byte) {
	t := e.t
	t.Helper()
	reqBody := map[string]any{
		"amount_minor": amount,
		"currency":     "USD",
		"source_account": map[string]any{
			"account_holder": "Alice Example",
			"account_number": "000123456789",
			"bank_code":      "021000021",
		},
		"destination_account": map[string]any{
			"account_holder": "Bob Example",
			"account_number": "987654321000",
			"bank_code":      "021000021",
		},
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		t.Fatalf("marshal create request: %v", err)
	}
	req, err := http.NewRequestWithContext(e.ctx, http.MethodPost, e.server.URL+"/v1/transfers", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("build create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if e.flowKey != "" {
		req.Header.Set(flowHeader, e.flowKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var summary transferSummaryDTO
	if resp.StatusCode == http.StatusCreated {
		if err := json.Unmarshal(body, &summary); err != nil {
			t.Fatalf("decode transfer summary: %v body=%s", err, body)
		}
	}
	return resp.StatusCode, summary, body
}

func (e *testEnv) createTransferRaw(reqBody map[string]any) (int, transferSummaryDTO, []byte) {
	t := e.t
	t.Helper()
	payload, err := json.Marshal(reqBody)
	if err != nil {
		t.Fatalf("marshal raw create request: %v", err)
	}
	req, err := http.NewRequestWithContext(e.ctx, http.MethodPost, e.server.URL+"/v1/transfers", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("build raw create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+customerAToken)
	if e.flowKey != "" {
		req.Header.Set(flowHeader, e.flowKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("raw create transfer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var summary transferSummaryDTO
	if resp.StatusCode == http.StatusCreated {
		if err := json.Unmarshal(body, &summary); err != nil {
			t.Fatalf("decode raw transfer summary: %v body=%s", err, body)
		}
	}
	return resp.StatusCode, summary, body
}

func (e *testEnv) getTransfer(token, transferID string) (int, transferSummaryDTO, []byte) {
	t := e.t
	t.Helper()
	req, err := http.NewRequestWithContext(e.ctx, http.MethodGet, e.server.URL+"/v1/transfers/"+transferID, nil)
	if err != nil {
		t.Fatalf("build get transfer request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get transfer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var summary transferSummaryDTO
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &summary); err != nil {
			t.Fatalf("decode transfer summary: %v body=%s", err, body)
		}
	}
	return resp.StatusCode, summary, body
}

func (e *testEnv) postWebhook(transferID, eventID, eventType, providerReference, failureCode string, occurredAt time.Time, sign func(timestamp string, body []byte) (string, string)) (int, []byte) {
	t := e.t
	t.Helper()
	data := map[string]any{
		"transfer_id":        transferID,
		"provider_reference": providerReference,
	}
	if failureCode != "" {
		data["failure_code"] = failureCode
	}
	payload, err := json.Marshal(map[string]any{
		"id":          eventID,
		"type":        eventType,
		"occurred_at": occurredAt.UTC().Format(time.RFC3339),
		"data":        data,
	})
	if err != nil {
		t.Fatalf("marshal webhook: %v", err)
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	signature, contentSignature := sign(timestamp, payload)
	req, err := http.NewRequestWithContext(e.ctx, http.MethodPost, e.server.URL+"/v1/webhooks/payment-provider", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("build webhook request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if e.flowKey != "" {
		req.Header.Set(flowHeader, e.flowKey)
	}
	if signature != "" {
		req.Header.Set("X-Payment-Provider-Timestamp", signature)
	}
	if contentSignature != "" {
		req.Header.Set("X-Payment-Provider-Signature", contentSignature)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post webhook: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

func (e *testEnv) postRawWebhook(payload []byte, timestamp, signature string) (int, []byte) {
	t := e.t
	t.Helper()
	req, err := http.NewRequestWithContext(e.ctx, http.MethodPost, e.server.URL+"/v1/webhooks/payment-provider", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("build raw webhook request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if e.flowKey != "" {
		req.Header.Set(flowHeader, e.flowKey)
	}
	if timestamp != "" {
		req.Header.Set("X-Payment-Provider-Timestamp", timestamp)
	}
	if signature != "" {
		req.Header.Set("X-Payment-Provider-Signature", signature)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post raw webhook: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

func (e *testEnv) postWebhookPayload(payload []byte, timestamp string) (int, []byte) {
	t := e.t
	t.Helper()
	return e.postRawWebhook(payload, timestamp, signatureFor(webhookSecret, timestamp, payload))
}

func signatureFor(secret, timestamp string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(payload)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func validSigner(secret string) func(timestamp string, body []byte) (string, string) {
	return func(timestamp string, body []byte) (string, string) {
		return timestamp, signatureFor(secret, timestamp, body)
	}
}

func (e *testEnv) getLedgerPosting(token, transferID string) (int, ledgerPostingDTO, []byte) {
	t := e.t
	t.Helper()
	req, _ := http.NewRequestWithContext(e.ctx, http.MethodGet, e.server.URL+"/v1/ledger/postings/"+transferID, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get ledger posting: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var posting ledgerPostingDTO
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &posting); err != nil {
			t.Fatalf("decode posting: %v body=%s", err, body)
		}
	}
	return resp.StatusCode, posting, body
}

func (e *testEnv) getBalances(token, accountID string) (int, []accountBalanceDTO, []byte) {
	t := e.t
	t.Helper()
	url := e.server.URL + "/v1/ledger/accounts/" + accountID + "/balances"
	req, _ := http.NewRequestWithContext(e.ctx, http.MethodGet, url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get balances: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var balances []accountBalanceDTO
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &balances); err != nil {
			t.Fatalf("decode balances: %v body=%s", err, body)
		}
	}
	return resp.StatusCode, balances, body
}

func (e *testEnv) getComplianceReview(token, transferID string) (int, complianceReviewDTO, []byte) {
	t := e.t
	t.Helper()
	req, _ := http.NewRequestWithContext(e.ctx, http.MethodGet, e.server.URL+"/v1/compliance/reviews/"+transferID, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get compliance review: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var review complianceReviewDTO
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &review); err != nil {
			t.Fatalf("decode compliance review: %v body=%s", err, body)
		}
	}
	return resp.StatusCode, review, body
}

func (e *testEnv) recordComplianceDecision(token, transferID, decision, reason string) (int, complianceReviewDTO, []byte) {
	t := e.t
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"decision": decision,
		"reason":   reason,
	})
	if err != nil {
		t.Fatalf("marshal compliance decision: %v", err)
	}
	req, err := http.NewRequestWithContext(e.ctx, http.MethodPost, e.server.URL+"/v1/compliance/reviews/"+transferID+"/decision", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("build compliance decision request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if e.flowKey != "" {
		req.Header.Set(flowHeader, e.flowKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("record compliance decision: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	var review complianceReviewDTO
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &review); err != nil {
			t.Fatalf("decode compliance decision response: %v body=%s", err, body)
		}
	}
	return resp.StatusCode, review, body
}

func waitFor(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", description)
}

func decodeError(body []byte) errorDTO {
	var out errorDTO
	_ = json.Unmarshal(body, &out)
	return out
}

func ensureNoPlaintext(t *testing.T, data []byte, plaintexts ...string) {
	t.Helper()
	for _, plaintext := range plaintexts {
		if plaintext != "" && bytes.Contains(data, []byte(plaintext)) {
			t.Fatalf("found plaintext %q in protected data", plaintext)
		}
	}
}
