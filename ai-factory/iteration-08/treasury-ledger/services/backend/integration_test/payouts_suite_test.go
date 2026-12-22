//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

type retryPayoutResponse struct {
	PayoutID    string `json:"payout_id"`
	Status      string `json:"status"`
	RequestedBy string `json:"requested_by"`
	RetriedAt   string `json:"retried_at"`
}

func TestPayoutWebhookSettled(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusOK)

	payoutID := env.seedSubmittedPayoutUntraced(t, "exp-webhook-settled", 5000)
	flow := flowContext("payout-webhook-settled")

	res := env.doSignedWebhook(t, flow, bankWebhookPayload(
		payoutID,
		"ext-"+payoutID,
		"settled",
		"",
		"",
	))
	requireStatus(t, res, http.StatusOK)

	var accepted struct {
		PayoutID string `json:"payout_id"`
		Status   string `json:"status"`
	}
	res.decode(t, &accepted)
	if accepted.PayoutID != payoutID || accepted.Status != "accepted" {
		t.Fatalf("unexpected webhook response: %+v", accepted)
	}

	entry := env.waitForLedger(t, payoutID, "settled", 0, true)
	if entry.ExternalRef != "ext-"+payoutID {
		t.Fatalf("external_ref = %q, want %q", entry.ExternalRef, "ext-"+payoutID)
	}
	if got := env.eventCount(t, "payouts", "PayoutSettled", payoutID); got != 1 {
		t.Fatalf("PayoutSettled events = %d, want 1", got)
	}
}

func TestPayoutWebhookFailed(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusOK)

	payoutID := env.seedSubmittedPayoutUntraced(t, "exp-webhook-failed", 5000)
	flow := flowContext("payout-webhook-failed")

	res := env.doSignedWebhook(t, flow, bankWebhookPayload(
		payoutID,
		"ext-"+payoutID,
		"failed",
		"ach_return",
		"account closed",
	))
	requireStatus(t, res, http.StatusOK)

	entry := env.waitForLedger(t, payoutID, "retrying", 1, true)
	if entry.RetryCount != 1 {
		t.Fatalf("retry_count = %d, want 1", entry.RetryCount)
	}
	if got := env.eventCount(t, "payouts", "PayoutFailed", payoutID); got != 1 {
		t.Fatalf("PayoutFailed events = %d, want 1", got)
	}
	if got := env.eventCount(t, "payouts", "PayoutRetried", payoutID); got != 1 {
		t.Fatalf("PayoutRetried events = %d, want 1", got)
	}
}

func TestPayoutManualRetry(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusUnprocessableEntity)

	payoutID := env.seedRetryingPayoutUntraced(t, "exp-manual-retry", 5000)
	if got := env.eventCount(t, "payouts", "PayoutFailed", payoutID); got != 1 {
		t.Fatalf("seeded PayoutFailed events = %d, want 1", got)
	}
	if got := env.eventCount(t, "payouts", "PayoutRetried", payoutID); got != 1 {
		t.Fatalf("seeded PayoutRetried events = %d, want 1", got)
	}

	flow := flowContext("payout-manual-retry")
	res := env.retryPayoutHTTP(t, flow, tokenFinanceOps, payoutID)
	requireStatus(t, res, http.StatusOK)

	var retryRes retryPayoutResponse
	res.decode(t, &retryRes)
	if retryRes.PayoutID != payoutID || retryRes.Status != "retrying" || retryRes.RequestedBy != userFin1 {
		t.Fatalf("unexpected retry response: %+v", retryRes)
	}

	entry := env.waitForLedger(t, payoutID, "retrying", 2, true)
	if entry.RetryCount != 2 {
		t.Fatalf("ledger retry_count = %d, want 2", entry.RetryCount)
	}
	if got := env.eventCount(t, "payouts", "PayoutRetried", payoutID); got != 2 {
		t.Fatalf("PayoutRetried events = %d, want 2", got)
	}
}

func TestPayoutRetryNotFailedRejected(t *testing.T) {
	env := newTestEnv(t)
	payoutID := env.seedSettledPayoutUntraced(t, "exp-retry-rejected", 5000)

	flow := flowContext("payout-retry-not-failed-rejected")
	res := env.retryPayoutHTTP(t, flow, tokenFinanceOps, payoutID)
	requireStatus(t, res, http.StatusConflict)

	entry, status := env.payoutLedger(t, payoutID)
	if status != http.StatusOK {
		t.Fatalf("ledger status = %d, want 200", status)
	}
	if entry.Status != "settled" || entry.RetryCount != 0 {
		t.Fatalf("ledger after rejected retry = %+v", entry)
	}
	if got := env.eventCount(t, "payouts", "PayoutRetried", payoutID); got != 0 {
		t.Fatalf("PayoutRetried events = %d, want 0", got)
	}
}

func TestPayoutWebhookSignatureChecks(t *testing.T) {
	env := newTestEnv(t)
	nodesBefore := env.recorderNodeCount()
	payoutID := env.seedSubmittedPayoutUntraced(t, "exp-webhook-signature", 5000)
	if got := env.recorderNodeCount(); got != nodesBefore {
		t.Fatalf("untraced payout seed added %d trace nodes", got-nodesBefore)
	}

	payload := bankWebhookPayload(payoutID, "ext-"+payoutID, "settled", "", "")
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}
	ctx := context.Background()

	// Missing signature header.
	requireStatus(t, env.doWebhookRaw(t, ctx, body, nil), http.StatusUnauthorized)

	// Valid hex signature computed with the wrong secret.
	wrongSig := signBankWebhook("wrong-secret", body)
	requireStatus(t, env.doWebhookRaw(t, ctx, body, &wrongSig), http.StatusUnauthorized)

	// Signature computed over a different payload.
	otherBody, err := json.Marshal(bankWebhookPayload(payoutID, "ext-"+payoutID, "failed", "x", "y"))
	if err != nil {
		t.Fatalf("marshal tampered payload: %v", err)
	}
	tamperedSig := signBankWebhook(testWebhookSecret, otherBody)
	requireStatus(t, env.doWebhookRaw(t, ctx, body, &tamperedSig), http.StatusUnauthorized)

	// Malformed signature encoding.
	malformed := "not-hex"
	requireStatus(t, env.doWebhookRaw(t, ctx, body, &malformed), http.StatusUnauthorized)

	entry, status := env.payoutLedger(t, payoutID)
	if status != http.StatusOK || entry.Status != "submitted" {
		t.Fatalf("ledger after invalid signatures: status=%d entry=%+v", status, entry)
	}
	if got := env.eventCount(t, "payouts", "PayoutSettled", payoutID); got != 0 {
		t.Fatalf("PayoutSettled events = %d, want 0", got)
	}
	if got := env.recorderNodeCount(); got != nodesBefore {
		t.Fatalf("untraced webhook signature checks added %d trace nodes", got-nodesBefore)
	}
}
