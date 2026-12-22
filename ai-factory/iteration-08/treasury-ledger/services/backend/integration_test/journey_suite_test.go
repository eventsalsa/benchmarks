//go:build integration

package integration_test

import (
	"net/http"
	"testing"
)

func TestExpenseToPayoutSettled(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusOK)

	flow := flowContext("expense-to-payout-settled")
	const (
		expenseID   = "exp-journey-settled"
		amount      = int64(25000)
		description = "conference travel"
	)
	payoutID := "payout-" + expenseID

	submitted := env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, amount, description)
	if submitted.Status != "submitted" {
		t.Fatalf("submitted status = %q, want submitted", submitted.Status)
	}

	attached := env.attachReceiptHTTP(
		t,
		flow,
		tokenEmployee,
		expenseID,
		"rcpt-journey-1",
		"s3://receipts/journey-1.pdf",
	)
	if len(attached.ReceiptIDs) != 1 || attached.ReceiptIDs[0] != "rcpt-journey-1" {
		t.Fatalf("receipt_ids = %#v, want [rcpt-journey-1]", attached.ReceiptIDs)
	}

	approved := env.approveExpenseHTTP(t, flow, tokenManager, expenseID, userMgr1)
	if approved.Status != "approved" || approved.ApproverID != userMgr1 {
		t.Fatalf("unexpected approved summary: %+v", approved)
	}

	env.waitFor(t, "bank transfer request for "+payoutID, func() bool {
		return env.bankStub.requestCountFor(payoutID) > 0
	})
	for _, req := range env.bankStub.requestsSnapshot() {
		if req.PayoutID != payoutID {
			continue
		}
		if req.Method != http.MethodPost || req.Path != "/transfers" {
			t.Fatalf("bank request = %+v, want POST /transfers", req)
		}
		if req.IdempotencyKey != payoutID {
			t.Fatalf("Idempotency-Key = %q, want %q", req.IdempotencyKey, payoutID)
		}
		if req.AmountCents != amount {
			t.Fatalf("bank amount_cents = %d, want %d", req.AmountCents, amount)
		}
	}

	submittedEntry := env.waitForLedger(t, payoutID, "submitted", 0, true)
	if submittedEntry.ExpenseID != expenseID ||
		submittedEntry.RecipientID != userEmp1 ||
		submittedEntry.AmountCents != amount ||
		submittedEntry.AuditID != "audit-"+payoutID ||
		submittedEntry.IdempotencyKey != payoutID ||
		submittedEntry.ExternalRef != "ext-"+payoutID {
		t.Fatalf("unexpected submitted ledger entry: %+v", submittedEntry)
	}

	res := env.doSignedWebhook(t, flow, bankWebhookPayload(
		payoutID,
		"ext-"+payoutID,
		"settled",
		"",
		"",
	))
	requireStatus(t, res, http.StatusOK)

	settledEntry := env.waitForLedger(t, payoutID, "settled", 0, true)
	if settledEntry.Status != "settled" || settledEntry.ExternalRef != "ext-"+payoutID {
		t.Fatalf("unexpected settled ledger entry: %+v", settledEntry)
	}

	for _, eventType := range []string{"PayoutQueued", "PayoutSubmissionPrepared", "PayoutSubmitted", "PayoutSettled"} {
		if got := env.eventCount(t, "payouts", eventType, payoutID); got != 1 {
			t.Fatalf("%s events = %d, want 1", eventType, got)
		}
	}
	if got := env.eventCount(t, "payouts", "PayoutAuditRecorded", "audit-"+payoutID); got != 1 {
		t.Fatalf("PayoutAuditRecorded events = %d, want 1", got)
	}
	if got := env.bankStub.requestCountFor(payoutID); got != 1 {
		t.Fatalf("bank transfer requests for %s = %d, want 1", payoutID, got)
	}
}

func TestExpenseToPayoutBankRejected(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusUnprocessableEntity)

	flow := flowContext("expense-to-payout-bank-rejected")
	const (
		expenseID   = "exp-journey-rejected"
		amount      = int64(5000)
		description = "office supplies"
	)
	payoutID := "payout-" + expenseID

	submitted := env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, amount, description)
	if submitted.Status != "submitted" {
		t.Fatalf("submitted status = %q, want submitted", submitted.Status)
	}

	// Amount <= 10000 requires no receipt.
	approved := env.approveExpenseHTTP(t, flow, tokenManager, expenseID, userMgr1)
	if approved.Status != "approved" {
		t.Fatalf("approved status = %q, want approved", approved.Status)
	}

	env.waitFor(t, "bank transfer request for "+payoutID, func() bool {
		return env.bankStub.requestCountFor(payoutID) > 0
	})
	for _, req := range env.bankStub.requestsSnapshot() {
		if req.PayoutID != payoutID {
			continue
		}
		if req.IdempotencyKey != payoutID {
			t.Fatalf("Idempotency-Key = %q, want %q", req.IdempotencyKey, payoutID)
		}
		if req.AmountCents != amount {
			t.Fatalf("bank amount_cents = %d, want %d", req.AmountCents, amount)
		}
	}

	entry := env.waitForLedger(t, payoutID, "retrying", 1, true)
	if entry.ExpenseID != expenseID ||
		entry.RecipientID != userEmp1 ||
		entry.AmountCents != amount ||
		entry.AuditID != "audit-"+payoutID {
		t.Fatalf("unexpected retrying ledger entry: %+v", entry)
	}

	for _, eventType := range []string{"PayoutQueued", "PayoutSubmissionPrepared", "PayoutFailed", "PayoutRetried"} {
		if got := env.eventCount(t, "payouts", eventType, payoutID); got != 1 {
			t.Fatalf("%s events = %d, want 1", eventType, got)
		}
	}
	if got := env.eventCount(t, "payouts", "PayoutAuditRecorded", "audit-"+payoutID); got != 1 {
		t.Fatalf("PayoutAuditRecorded events = %d, want 1", got)
	}
	if got := env.eventCount(t, "payouts", "PayoutSubmitted", payoutID); got != 0 {
		t.Fatalf("PayoutSubmitted events = %d, want 0", got)
	}
	if got := env.bankStub.requestCountFor(payoutID); got != 1 {
		t.Fatalf("bank transfer requests for %s = %d, want 1", payoutID, got)
	}
}
