//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestAuthRolesAndOwnership(t *testing.T) {
	env := startTestEnv(t, nil)

	healthResp, err := http.Get(env.server.URL + "/healthz")
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	_ = healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", healthResp.StatusCode)
	}

	status, _, body := env.createTransfer("", 1000)
	if status != http.StatusUnauthorized {
		t.Fatalf("create without token status = %d body=%s", status, body)
	}
	status, _, body = env.createTransfer("unknown-token", 1000)
	if status != http.StatusUnauthorized {
		t.Fatalf("create with unknown token status = %d body=%s", status, body)
	}
	status, _, body = env.createTransfer(ledgerToken, 1000)
	if status != http.StatusForbidden {
		t.Fatalf("create with ledger token status = %d body=%s", status, body)
	}

	// Whitespace-only banking details pass schema minimum length and are rejected by the domain.
	invalidBody := map[string]any{
		"amount_minor": 1000,
		"currency":     "USD",
		"source_account": map[string]any{
			"account_holder": "   ",
			"account_number": "000123456789",
			"bank_code":      "021000021",
		},
		"destination_account": map[string]any{
			"account_holder": "Bob Example",
			"account_number": "987654321000",
			"bank_code":      "021000021",
		},
	}
	payload, _ := json.Marshal(invalidBody)
	req, _ := http.NewRequestWithContext(env.ctx, http.MethodPost, env.server.URL+"/v1/transfers", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+customerAToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("invalid create: %v", err)
	}
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	_ = resp.Body.Close()
	invalidRespBody := buf.Bytes()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid account details status = %d body=%s", resp.StatusCode, invalidRespBody)
	}

	status, createdA, body := env.createTransfer(customerAToken, 1000)
	if status != http.StatusCreated {
		t.Fatalf("create A status = %d body=%s", status, body)
	}
	status, _, body = env.getTransfer(customerBToken, createdA.TransferID)
	if status != http.StatusForbidden {
		t.Fatalf("customer B get A status = %d body=%s", status, body)
	}
	status, _, body = env.getTransfer(ledgerToken, createdA.TransferID)
	if status != http.StatusForbidden {
		t.Fatalf("ledger get transfer status = %d body=%s", status, body)
	}
	status, _, body = env.getTransfer(customerAToken, "33333333-3333-4333-8333-333333333333")
	if status != http.StatusNotFound {
		t.Fatalf("missing transfer status = %d body=%s", status, body)
	}
	status, _, body = env.getLedgerPosting(customerAToken, createdA.TransferID)
	if status != http.StatusForbidden {
		t.Fatalf("customer get posting status = %d body=%s", status, body)
	}
	status, _, body = env.getBalances(customerAToken, "customer_funds:"+customerAID)
	if status != http.StatusForbidden {
		t.Fatalf("customer get balances status = %d body=%s", status, body)
	}
	status, _, body = env.getLedgerPosting(ledgerToken, createdA.TransferID)
	if status != http.StatusNotFound {
		t.Fatalf("missing posting status = %d body=%s", status, body)
	}
	status, balances, body := env.getBalances(ledgerToken, "customer_funds:"+customerAID)
	if status != http.StatusOK || len(balances) != 0 {
		t.Fatalf("empty balances status = %d balances=%v body=%s", status, balances, body)
	}
	if string(bytes.TrimSpace(body)) != "[]" {
		t.Fatalf("empty balances body = %s, want []", body)
	}
}
