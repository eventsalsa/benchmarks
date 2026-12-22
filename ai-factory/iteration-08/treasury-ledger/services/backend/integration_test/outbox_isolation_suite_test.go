//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	cqrsmessaging "eventsalsa.dev/cqrs/messaging"

	expensescontracts "treasury-ledger/backend/internal/component/expenses/public/events"
	contractv2 "treasury-ledger/backend/internal/component/expenses/public/events/v2"
	payoutscommands "treasury-ledger/backend/internal/component/payouts/public/commands"
)

func TestOutboxMultiCommandIsolation(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusOK)
	nodesBefore := env.recorderNodeCount()

	const (
		expenseID = "exp-iso-audit"
		payoutID  = "payout-exp-iso-audit"
	)
	env.setAuditFailurePayout(payoutID)

	err := env.cmdBus.Dispatch(context.Background(), payoutscommands.QueuePayout{
		PayoutID:    payoutID,
		ExpenseID:   expenseID,
		RecipientID: userEmp1,
		AmountCents: 5000,
		QueuedAt:    time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("dispatch QueuePayout: %v", err)
	}

	env.waitFor(t, "poison message for RecordPayoutAudit", func() bool {
		for _, msg := range env.poisonMessagesSnapshot() {
			if msg.Metadata[cqrsmessaging.MetaType] == "RecordPayoutAudit" {
				return true
			}
		}
		return false
	})
	env.waitForLedger(t, payoutID, "submitted", 0, false)

	if got := env.subscriberAttemptCount("prepare_bank_submission_subscriber"); got != 1 {
		t.Fatalf("PrepareBankSubmission subscriber attempts = %d, want exactly 1", got)
	}
	if got := env.subscriberSuccessCount("prepare_bank_submission_subscriber"); got != 1 {
		t.Fatalf("PrepareBankSubmission subscriber successes = %d, want exactly 1", got)
	}
	if got := env.eventCount(t, "payouts", "PayoutSubmissionPrepared", payoutID); got != 1 {
		t.Fatalf("PayoutSubmissionPrepared events = %d, want exactly 1", got)
	}
	if got := env.auditRetryAttempts(); got < 2 {
		t.Fatalf("RecordPayoutAudit retry attempts = %d, want >= 2", got)
	}
	if got := env.subscriberSuccessCount("record_payout_audit_subscriber"); got != 0 {
		t.Fatalf("RecordPayoutAudit subscriber successes = %d, want 0", got)
	}
	if got := env.eventCount(t, "payouts", "PayoutAuditRecorded", "audit-"+payoutID); got != 0 {
		t.Fatalf("PayoutAuditRecorded events = %d, want 0", got)
	}

	var auditPoison *poisonMessageRecord
	for _, msg := range env.poisonMessagesSnapshot() {
		if msg.Metadata[cqrsmessaging.MetaType] == "RecordPayoutAudit" {
			copied := msg
			auditPoison = &copied
			break
		}
	}
	if auditPoison == nil {
		t.Fatal("missing RecordPayoutAudit poison message")
	}
	var poisonedCmd payoutscommands.RecordPayoutAudit
	if err := json.Unmarshal(auditPoison.Payload, &poisonedCmd); err != nil {
		t.Fatalf("decode poisoned RecordPayoutAudit payload: %v", err)
	}
	if poisonedCmd.PayoutID != payoutID {
		t.Fatalf("poisoned RecordPayoutAudit payout_id = %q, want %q", poisonedCmd.PayoutID, payoutID)
	}

	if got := env.recorderNodeCount(); got != nodesBefore {
		t.Fatalf("untraced outbox isolation flow added %d trace nodes", got-nodesBefore)
	}
}

func TestBankTransferServerErrorRetriesAndDeadLetters(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusInternalServerError)
	nodesBefore := env.recorderNodeCount()

	const (
		expenseID = "exp-iso-5xx"
		payoutID  = "payout-exp-iso-5xx"
	)
	err := env.cmdBus.Dispatch(context.Background(), payoutscommands.QueuePayout{
		PayoutID:    payoutID,
		ExpenseID:   expenseID,
		RecipientID: userEmp1,
		AmountCents: 5000,
		QueuedAt:    time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("dispatch QueuePayout: %v", err)
	}

	env.waitFor(t, "consumer poison for bank_transfer_policy", func() bool {
		for _, poison := range env.consumerPoisonSnapshot() {
			if poison.HandlerName == "bank_transfer_policy" {
				return true
			}
		}
		return false
	})
	env.waitForLedger(t, payoutID, "prepared", 0, false)

	requests := env.bankStub.requestsSnapshot()
	attempts := 0
	for _, req := range requests {
		if req.PayoutID != payoutID {
			continue
		}
		attempts++
		if req.IdempotencyKey != payoutID {
			t.Fatalf("Idempotency-Key = %q, want %q", req.IdempotencyKey, payoutID)
		}
	}
	if attempts < 2 {
		t.Fatalf("bank gateway attempts = %d, want >= 2 retries", attempts)
	}

	var poisonRecord *consumerPoisonRecord
	for _, poison := range env.consumerPoisonSnapshot() {
		if poison.HandlerName == "bank_transfer_policy" {
			copied := poison
			poisonRecord = &copied
			break
		}
	}
	if poisonRecord == nil {
		t.Fatal("missing bank_transfer_policy poison record")
	}
	if len(poisonRecord.Events) != 1 || poisonRecord.Events[0].EventType != "PayoutSubmissionPrepared" {
		t.Fatalf("poison events = %+v, want single PayoutSubmissionPrepared", poisonRecord.Events)
	}
	if poisonRecord.Cause == nil || !strings.Contains(poisonRecord.Cause.Error(), "500") {
		t.Fatalf("poison cause = %v, want 500 status error", poisonRecord.Cause)
	}
	if got := env.eventCount(t, "payouts", "PayoutSubmissionPrepared", payoutID); got != 1 {
		t.Fatalf("PayoutSubmissionPrepared events = %d, want 1", got)
	}
	if got := env.eventCount(t, "payouts", "PayoutSubmitted", payoutID); got != 0 {
		t.Fatalf("PayoutSubmitted events = %d, want 0", got)
	}
	if got := env.eventCount(t, "payouts", "PayoutFailed", payoutID); got != 0 {
		t.Fatalf("PayoutFailed events = %d, want 0", got)
	}
	if got := env.recorderNodeCount(); got != nodesBefore {
		t.Fatalf("untraced 5xx flow added %d trace nodes", got-nodesBefore)
	}
}

func TestDuplicateExpenseApprovedContractConverges(t *testing.T) {
	env := newTestEnv(t)
	env.bankStub.setStatus(http.StatusOK)
	nodesBefore := env.recorderNodeCount()
	ctx := context.Background()

	const (
		expenseID = "exp-dup-contract"
		amount    = int64(5000)
	)
	env.submitExpenseHTTP(t, ctx, tokenEmployee, expenseID, userEmp1, amount, "duplicate contract check")
	env.approveExpenseHTTP(t, ctx, tokenManager, expenseID, userMgr1)
	payoutID := "payout-" + expenseID
	env.waitForLedger(t, payoutID, "submitted", 0, true)

	if got := env.subscriberSuccessCount("expense_approved_subscriber"); got != 1 {
		t.Fatalf("initial expense_approved_subscriber successes = %d, want 1", got)
	}
	streamEventsBefore := env.streamEventCount(t, "payouts", payoutID)

	contract := &contractv2.ExpenseApprovedV2{
		ExpenseId:   expenseID,
		SubmitterId: userEmp1,
		ApproverId:  userMgr1,
		AmountCents: amount,
		Currency:    "USD",
		CostCenter:  "GENERAL",
		ApprovedAt:  "2026-01-01T00:00:00Z",
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		t.Fatalf("marshal ExpenseApprovedV2: %v", err)
	}
	msg := message.NewMessage(watermill.NewUUID(), payload)
	msg.Metadata.Set(cqrsmessaging.MetaType, expensescontracts.TopicExpenseApprovedV2)
	if err := env.capturePub.Publish(expensescontracts.TopicExpenseApprovedV2, msg); err != nil {
		t.Fatalf("publish duplicate contract: %v", err)
	}

	env.waitFor(t, "duplicate contract delivery to expense_approved_subscriber", func() bool {
		return env.subscriberSuccessCount("expense_approved_subscriber") >= 2
	})

	if got := env.streamEventCount(t, "payouts", payoutID); got != streamEventsBefore {
		t.Fatalf("Payout stream events after duplicate = %d, want %d", got, streamEventsBefore)
	}
	if got := env.eventCount(t, "payouts", "PayoutQueued", payoutID); got != 1 {
		t.Fatalf("PayoutQueued events = %d, want 1", got)
	}
	if got := env.queryInt(t, `SELECT COUNT(*) FROM payouts.payout_ledger WHERE payout_id = $1`, payoutID); got != 1 {
		t.Fatalf("payout_ledger rows = %d, want 1", got)
	}
	if got := len(env.poisonMessagesSnapshot()); got != 0 {
		t.Fatalf("poison messages = %d, want 0", got)
	}
	if got := len(env.consumerPoisonSnapshot()); got != 0 {
		t.Fatalf("consumer poison records = %d, want 0", got)
	}
	if got := env.recorderNodeCount(); got != nodesBefore {
		t.Fatalf("untraced duplicate contract flow added %d trace nodes", got-nodesBefore)
	}
}
