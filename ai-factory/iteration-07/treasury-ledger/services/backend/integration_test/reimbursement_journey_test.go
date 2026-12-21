//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/bootstrap"
)

func TestScenarioExpenseReimbursementSettled(t *testing.T) {
	env := newTestEnv(t, true)
	flow := "expense-reimbursement-settled"
	expenseID := "exp-settled-1"
	payoutID := "payout-" + expenseID

	status, body := env.submitExpense(t, flow, "emp-1", expenseID, "Annual conference", 25000, "USD")
	requireStatus(t, status, http.StatusCreated, body)

	status, body = env.attachReceipt(t, flow, "emp-1", expenseID, "rcpt-settled-1", "s3://receipts/settled-1")
	requireStatus(t, status, http.StatusOK, body)

	status, body = env.approveExpense(t, flow, "mgr-1", expenseID, "ENG-42")
	requireStatus(t, status, http.StatusOK, body)

	summary, summaryStatus := env.getExpenseSummary(t, expenseID)
	if summaryStatus != http.StatusOK {
		t.Fatalf("GET expense status = %d, want 200", summaryStatus)
	}
	if summary.CostCenter != "ENG-42" {
		t.Fatalf("expense summary cost_center = %q, want ENG-42", summary.CostCenter)
	}

	queued := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout ledger queued", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED"
	})
	if queued.ExpenseID != expenseID || queued.SubmitterID != "emp-1" || queued.AmountCents != 25000 ||
		queued.Currency != "USD" || queued.CostCenter != "ENG-42" {
		t.Fatalf("unexpected queued payout ledger entry: %+v", queued)
	}

	waitFor(t, 15*time.Second, "bank gateway accepted call", func() bool {
		return bankStub.CallCount(payoutID) == 1
	})
	calls := bankStub.CallsFor(payoutID)
	if len(calls) != 1 {
		t.Fatalf("bank calls = %d, want 1", len(calls))
	}
	assertBankTransferCall(t, calls[0], payoutID, expenseID, "emp-1", 25000, "USD")

	status, body = env.sendWebhook(t, flow, webhookRequest{
		PayoutID:      payoutID,
		WebhookID:     "wh-settled-1",
		Status:        "settled",
		BankReference: "bank-ref-settled",
	})
	requireStatus(t, status, http.StatusOK, body)

	settled := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout ledger settled", func(entry payoutLedgerLike) bool {
		return entry.Status == "SETTLED" && entry.BankReference == "bank-ref-settled"
	})

	status, body = env.sendWebhook(t, flow, webhookRequest{
		PayoutID:      payoutID,
		WebhookID:     "wh-settled-1",
		Status:        "settled",
		BankReference: "bank-ref-settled",
	})
	requireStatus(t, status, http.StatusOK, body)

	time.Sleep(100 * time.Millisecond)
	afterDuplicate, afterStatus := env.getPayoutLedger(t, payoutID)
	if afterStatus != http.StatusOK {
		t.Fatalf("GET payout ledger status = %d, want 200", afterStatus)
	}
	if afterDuplicate.Version != settled.Version || afterDuplicate.Status != settled.Status ||
		afterDuplicate.BankReference != settled.BankReference {
		t.Fatalf("duplicate webhook changed ledger: before=%+v after=%+v", settled, afterDuplicate)
	}
}

func TestScenarioExpenseReimbursementFailedAndRetried(t *testing.T) {
	env := newTestEnv(t, true)
	flow := "expense-reimbursement-failed-and-retried"
	expenseID := "exp-failed-1"
	payoutID := "payout-" + expenseID

	bankStub.SetRule(payoutID, http.StatusUnprocessableEntity, `{"reason":"account closed"}`)

	status, body := env.submitExpense(t, flow, "emp-1", expenseID, "Flight change", 41000, "USD")
	requireStatus(t, status, http.StatusCreated, body)

	status, body = env.approveExpense(t, flow, "mgr-1", expenseID, "")
	requireStatus(t, status, http.StatusOK, body)

	failed := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout ledger failed", func(entry payoutLedgerLike) bool {
		return entry.Status == "FAILED" && entry.FailureReason == "account closed"
	})
	if failed.AttemptCount != 1 || failed.ExpenseID != expenseID || failed.CostCenter != "GENERAL" {
		t.Fatalf("unexpected failed payout ledger entry: %+v", failed)
	}

	waitFor(t, 15*time.Second, "bank rejection call", func() bool {
		return bankStub.CallCount(payoutID) == 1
	})
	firstCall := bankStub.CallsFor(payoutID)[0]
	assertBankTransferCall(t, firstCall, payoutID, expenseID, "emp-1", 41000, "USD")
	if firstCall.Status != http.StatusUnprocessableEntity {
		t.Fatalf("first bank call status = %d, want 422", firstCall.Status)
	}

	bankStub.SetRule(payoutID, http.StatusAccepted, `{"status":"accepted"}`)

	status, body = env.retryPayout(t, flow, "fin-7", payoutID)
	requireStatus(t, status, http.StatusOK, body)

	retried := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout ledger retried by finance ops", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED" && entry.RequestedBy == "finance-ops:fin-7" && entry.AttemptCount == 2
	})
	if retried.ExpenseID != expenseID {
		t.Fatalf("unexpected retried payout ledger entry: %+v", retried)
	}

	waitFor(t, 15*time.Second, "bank retry accepted call", func() bool {
		return bankStub.CallCount(payoutID) == 2
	})
	secondCall := bankStub.CallsFor(payoutID)[1]
	assertBankTransferCall(t, secondCall, payoutID, expenseID, "emp-1", 41000, "USD")
	if secondCall.Status != http.StatusAccepted {
		t.Fatalf("second bank call status = %d, want 202", secondCall.Status)
	}

	status, body = env.sendWebhook(t, flow, webhookRequest{
		PayoutID:      payoutID,
		WebhookID:     "wh-settled-failed",
		Status:        "settled",
		BankReference: "bank-ref-after-retry",
	})
	requireStatus(t, status, http.StatusOK, body)

	settled := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout ledger settled after retry", func(entry payoutLedgerLike) bool {
		return entry.Status == "SETTLED" && entry.BankReference == "bank-ref-after-retry"
	})
	if settled.RequestedBy != "finance-ops:fin-7" || settled.AttemptCount != 2 {
		t.Fatalf("unexpected settled retried payout ledger entry: %+v", settled)
	}
}

func TestScenarioExpenseReimbursementDeferredAutoRetry(t *testing.T) {
	env := newTestEnv(t, true)
	flow := "expense-reimbursement-deferred-auto-retry"
	expenseID := "exp-deferred-1"
	payoutID := "payout-" + expenseID

	status, body := env.submitExpense(t, flow, "emp-1", expenseID, "Workshop fee", 15500, "EUR")
	requireStatus(t, status, http.StatusCreated, body)

	status, body = env.approveExpense(t, flow, "mgr-1", expenseID)
	requireStatus(t, status, http.StatusOK, body)

	waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout ledger queued before deferral", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED"
	})
	waitFor(t, 15*time.Second, "initial bank gateway call", func() bool {
		return bankStub.CallCount(payoutID) == 1
	})

	status, body = env.sendWebhook(t, flow, webhookRequest{
		PayoutID:  payoutID,
		WebhookID: "wh-deferred-1",
		Status:    "deferred",
		Reason:    "bank cutoff window",
	})
	requireStatus(t, status, http.StatusOK, body)

	retried := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout auto-retried by recovery policy", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED" && entry.RequestedBy == "policy:payout-recovery" && entry.AttemptCount == 2
	})
	if retried.ExpenseID != expenseID || retried.CostCenter != "GENERAL" {
		t.Fatalf("unexpected auto-retried payout ledger entry: %+v", retried)
	}
	waitFor(t, 15*time.Second, "bank gateway retry call after deferral", func() bool {
		return bankStub.CallCount(payoutID) == 2
	})
	assertBankTransferCall(t, bankStub.CallsFor(payoutID)[1], payoutID, expenseID, "emp-1", 15500, "EUR")

	status, body = env.sendWebhook(t, flow, webhookRequest{
		PayoutID:      payoutID,
		WebhookID:     "wh-settled-deferred",
		Status:        "settled",
		BankReference: "bank-ref-deferred-settled",
	})
	requireStatus(t, status, http.StatusOK, body)

	settled := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout settled after auto retry", func(entry payoutLedgerLike) bool {
		return entry.Status == "SETTLED" && entry.BankReference == "bank-ref-deferred-settled"
	})
	if settled.RequestedBy != "policy:payout-recovery" || settled.AttemptCount != 2 {
		t.Fatalf("unexpected settled deferred payout ledger entry: %+v", settled)
	}
}

func TestPayoutSnapshotEveryFiveEvents(t *testing.T) {
	env := newTestEnv(t, false)
	expenseID := "exp-payout-snapshot-1"
	payoutID := "payout-" + expenseID

	status, body := env.submitExpense(t, "", "emp-1", expenseID, "Payout snapshot probe", 12300, "USD")
	requireStatus(t, status, http.StatusCreated, body)
	status, body = env.approveExpense(t, "", "mgr-1", expenseID)
	requireStatus(t, status, http.StatusOK, body)

	waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout queued before first deferral", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED" && entry.AttemptCount == 1
	})
	waitFor(t, 15*time.Second, "initial bank call before first deferral", func() bool {
		return bankStub.CallCount(payoutID) == 1
	})

	status, body = env.sendWebhook(t, "", webhookRequest{
		PayoutID:  payoutID,
		WebhookID: "wh-snapshot-deferred-1",
		Status:    "deferred",
		Reason:    "first cutoff window",
	})
	requireStatus(t, status, http.StatusOK, body)

	waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout queued after first retry", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED" && entry.RequestedBy == "policy:payout-recovery" && entry.AttemptCount == 2
	})
	waitFor(t, 15*time.Second, "bank call after first retry", func() bool {
		return bankStub.CallCount(payoutID) == 2
	})

	status, body = env.sendWebhook(t, "", webhookRequest{
		PayoutID:  payoutID,
		WebhookID: "wh-snapshot-deferred-2",
		Status:    "deferred",
		Reason:    "second cutoff window",
	})
	requireStatus(t, status, http.StatusOK, body)

	waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout queued after second retry", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED" && entry.RequestedBy == "policy:payout-recovery" && entry.AttemptCount == 3
	})
	waitFor(t, 15*time.Second, "bank call after second retry", func() bool {
		return bankStub.CallCount(payoutID) == 3
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var eventCount int
	if err := adminPool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM payouts.events
		WHERE stream_type = $1 AND stream_id = $2`, "Payout", payoutID).Scan(&eventCount); err != nil {
		t.Fatalf("count payouts.events: %v", err)
	}
	if eventCount != 5 {
		t.Fatalf("payout event count = %d, want 5", eventCount)
	}

	var streamVersion, schemaVersion int64
	err := adminPool.QueryRow(ctx, `
		SELECT stream_version, schema_version
		FROM payouts.snapshots
		WHERE stream_type = $1 AND stream_id = $2
		ORDER BY stream_version DESC
		LIMIT 1`, "Payout", payoutID).Scan(&streamVersion, &schemaVersion)
	if err != nil {
		t.Fatalf("query payouts.snapshots: %v", err)
	}
	if streamVersion != 5 || schemaVersion != 1 {
		t.Fatalf("snapshot = (version=%d, schema=%d), want (5, 1)", streamVersion, schemaVersion)
	}
}

func TestHistoricalV1ReplayUpcastsToV2(t *testing.T) {
	const (
		expenseID = "exp-hist-1"
		payoutID  = "payout-exp-hist-1"
	)

	env := newTestEnv(t, false, func(_ *bootstrap.Options) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		execSeed := func(query string, args ...any) {
			t.Helper()
			if _, err := adminPool.Exec(ctx, query, args...); err != nil {
				t.Fatalf("seed historical v1 event: %v", err)
			}
		}

		execSeed(`
			INSERT INTO expenses.events (
				stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata
			) VALUES ('Expense', $1, 1, '10000000-0000-4000-8000-000000000001', 'ExpenseSubmitted', 1, $2, '{}'::jsonb)`,
			expenseID,
			[]byte(`{"expense_id":"exp-hist-1","submitter_id":"emp-hist-1","title":"Historical v1 expense","amount_cents":8800,"currency":""}`),
		)
		execSeed(`
			INSERT INTO expenses.events (
				stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata
			) VALUES ('Expense', $1, 2, '10000000-0000-4000-8000-000000000002', 'ExpenseApproved', 1, $2, '{}'::jsonb)`,
			expenseID,
			[]byte(`{"expense_id":"exp-hist-1","submitter_id":"emp-hist-1","approver_id":"mgr-hist-1","amount_cents":8800,"currency":""}`),
		)
		execSeed(`
			INSERT INTO expenses.stream_heads (stream_type, stream_id, stream_version)
			VALUES ('Expense', $1, 2)
			ON CONFLICT (stream_type, stream_id) DO UPDATE SET
				stream_version = EXCLUDED.stream_version,
				updated_at = NOW()`,
			expenseID,
		)

		execSeed(`
			INSERT INTO payouts.events (
				stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata
			) VALUES ('Payout', $1, 1, '10000000-0000-4000-8000-000000000003', 'PayoutQueued', 1, $2, '{}'::jsonb)`,
			payoutID,
			[]byte(`{"payout_id":"payout-exp-hist-1","expense_id":"exp-hist-1","submitter_id":"emp-hist-1","amount_cents":8800,"currency":""}`),
		)
		execSeed(`
			INSERT INTO payouts.stream_heads (stream_type, stream_id, stream_version)
			VALUES ('Payout', $1, 1)
			ON CONFLICT (stream_type, stream_id) DO UPDATE SET
				stream_version = EXCLUDED.stream_version,
				updated_at = NOW()`,
			payoutID,
		)
	})

	status, body := env.approveExpense(t, "", "mgr-hist-1", expenseID)
	requireStatus(t, status, http.StatusOK, body)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var expenseEventCount int
	if err := adminPool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM expenses.events
		WHERE stream_type = 'Expense' AND stream_id = $1`, expenseID).Scan(&expenseEventCount); err != nil {
		t.Fatalf("count historical expense events: %v", err)
	}
	if expenseEventCount != 2 {
		t.Fatalf("historical expense event count = %d, want 2 (idempotent approve must emit no event)", expenseEventCount)
	}

	queued := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "historical v1 payout ledger projection", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED" && entry.Currency == "USD" && entry.CostCenter == "GENERAL"
	})
	if queued.ExpenseID != expenseID || queued.SubmitterID != "emp-hist-1" || queued.AmountCents != 8800 {
		t.Fatalf("unexpected historical payout ledger entry: %+v", queued)
	}

	status, body = env.sendWebhook(t, "", webhookRequest{
		PayoutID:      payoutID,
		WebhookID:     "wh-hist-settled-1",
		Status:        "settled",
		BankReference: "bank-ref-hist-1",
	})
	requireStatus(t, status, http.StatusOK, body)

	settled := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "historical v1 payout settled", func(entry payoutLedgerLike) bool {
		return entry.Status == "SETTLED" && entry.BankReference == "bank-ref-hist-1" &&
			entry.Currency == "USD" && entry.CostCenter == "GENERAL"
	})
	if settled.ExpenseID != expenseID {
		t.Fatalf("unexpected settled historical payout ledger entry: %+v", settled)
	}
}

func TestTransientGateway5xxRetriesThenDeadLetters(t *testing.T) {
	deadLetters := make(chan bootstrap.DeadLetter, 4)
	env := newTestEnv(t, false, func(opts *bootstrap.Options) {
		opts.OnDeadLetter = func(deadLetter bootstrap.DeadLetter) {
			deadLetters <- deadLetter
		}
	})
	expenseID := "exp-dlq-1"
	payoutID := "payout-" + expenseID

	bankStub.SetRule(payoutID, http.StatusInternalServerError, `{"error":"bank unavailable"}`)

	status, body := env.submitExpense(t, "", "emp-1", expenseID, "DLQ probe", 9000, "USD")
	requireStatus(t, status, http.StatusCreated, body)
	status, body = env.approveExpense(t, "", "mgr-1", expenseID)
	requireStatus(t, status, http.StatusOK, body)

	waitFor(t, 15*time.Second, "three bank 5xx attempts", func() bool {
		return bankStub.CallCount(payoutID) == 3
	})

	var deadLetter bootstrap.DeadLetter
	select {
	case deadLetter = <-deadLetters:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for consumer dead-letter record")
	}
	if deadLetter.HandlerName != "bank_payout_policy" {
		t.Fatalf("dead letter handler = %q, want bank_payout_policy", deadLetter.HandlerName)
	}
	event, ok := containsEventType(deadLetter.Events, "PayoutQueued")
	if !ok || event.StreamID != payoutID {
		t.Fatalf("dead letter events = %+v, want PayoutQueued for %s", deadLetter.Events, payoutID)
	}
	if deadLetter.Cause == nil || !strings.Contains(deadLetter.Cause.Error(), "500") {
		t.Fatalf("dead letter cause = %v, want HTTP 500 retryable error", deadLetter.Cause)
	}

	time.Sleep(200 * time.Millisecond)
	if calls := bankStub.CallCount(payoutID); calls != 3 {
		t.Fatalf("bank calls after retry exhaustion = %d, want 3", calls)
	}

	ledger := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout ledger remains queued after DLQ", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED"
	})
	if ledger.FailureReason != "" {
		t.Fatalf("ledger failure reason = %q, want empty", ledger.FailureReason)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var failedEvents int
	err := adminPool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM payouts.events
		WHERE stream_type = 'Payout' AND stream_id = $1 AND event_type = 'PayoutFailed'`, payoutID).Scan(&failedEvents)
	if err != nil {
		t.Fatalf("count PayoutFailed events: %v", err)
	}
	if failedEvents != 0 {
		t.Fatalf("PayoutFailed event count = %d, want 0", failedEvents)
	}
	select {
	case extra := <-deadLetters:
		t.Fatalf("unexpected extra dead letter: %+v", extra)
	default:
	}
}

func TestInvalidWebhookSignatureRejected(t *testing.T) {
	env := newTestEnv(t, false)
	payload, err := json.Marshal(webhookRequest{
		PayoutID:      "payout-missing",
		WebhookID:     "wh-invalid-1",
		Status:        "settled",
		BankReference: "ref",
	})
	if err != nil {
		t.Fatalf("marshal webhook: %v", err)
	}
	now := time.Now().UTC()

	status, body := env.sendWebhookRaw(
		t,
		"",
		payload,
		"sha256="+strings.Repeat("00", 32),
		now.Format(time.RFC3339),
	)
	requireStatus(t, status, http.StatusUnauthorized, body)

	status, body = env.sendWebhookRaw(
		t,
		"",
		payload,
		signWebhook(env.secret, payload),
		now.Add(-10*time.Minute).Format(time.RFC3339),
	)
	requireStatus(t, status, http.StatusUnauthorized, body)

	status, body = env.sendWebhookRaw(t, "", payload, "", now.Format(time.RFC3339))
	requireStatus(t, status, http.StatusUnauthorized, body)

	if _, getStatus := env.getPayoutLedger(t, "payout-missing"); getStatus != http.StatusNotFound {
		t.Fatalf("GET missing payout status = %d, want 404", getStatus)
	}
}

func TestFailedWebhookMarksPayoutFailed(t *testing.T) {
	env := newTestEnv(t, true)
	flow := "expense-reimbursement-webhook-failed"
	expenseID := "exp-failed-webhook-1"
	payoutID := "payout-" + expenseID

	status, body := env.submitExpense(t, flow, "emp-1", expenseID, "Failed webhook probe", 7300, "USD")
	requireStatus(t, status, http.StatusCreated, body)
	status, body = env.approveExpense(t, flow, "mgr-1", expenseID)
	requireStatus(t, status, http.StatusOK, body)

	waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout queued before failed webhook", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED"
	})
	waitFor(t, 15*time.Second, "bank call before failed webhook", func() bool {
		return bankStub.CallCount(payoutID) == 1
	})

	status, body = env.sendWebhook(t, flow, webhookRequest{
		PayoutID:  payoutID,
		WebhookID: "wh-failed-1",
		Status:    "failed",
		Reason:    "bank reported failed transfer",
	})
	requireStatus(t, status, http.StatusOK, body)

	failed := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout failed from webhook", func(entry payoutLedgerLike) bool {
		return entry.Status == "FAILED" && entry.FailureReason == "bank reported failed transfer"
	})
	if failed.ExpenseID != expenseID {
		t.Fatalf("unexpected failed payout ledger entry: %+v", failed)
	}
}

func TestDuplicateWebhookIsNoop(t *testing.T) {
	env := newTestEnv(t, false)
	expenseID := "exp-dupwh-1"
	payoutID := "payout-" + expenseID

	status, body := env.submitExpense(t, "", "emp-1", expenseID, "Duplicate webhook probe", 8200, "USD")
	requireStatus(t, status, http.StatusCreated, body)
	status, body = env.approveExpense(t, "", "mgr-1", expenseID)
	requireStatus(t, status, http.StatusOK, body)

	waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout queued before webhook", func(entry payoutLedgerLike) bool {
		return entry.Status == "QUEUED"
	})
	waitFor(t, 15*time.Second, "bank call before webhook", func() bool {
		return bankStub.CallCount(payoutID) == 1
	})

	webhook := webhookRequest{
		PayoutID:      payoutID,
		WebhookID:     "wh-dup-1",
		Status:        "settled",
		BankReference: "bank-ref-dup",
	}
	status, body = env.sendWebhook(t, "", webhook)
	requireStatus(t, status, http.StatusOK, body)

	settled := waitForPayoutLedger(t, env, payoutID, 15*time.Second, "payout settled", func(entry payoutLedgerLike) bool {
		return entry.Status == "SETTLED" && entry.BankReference == "bank-ref-dup"
	})

	status, body = env.sendWebhook(t, "", webhook)
	requireStatus(t, status, http.StatusOK, body)

	time.Sleep(100 * time.Millisecond)
	after, afterStatus := env.getPayoutLedger(t, payoutID)
	if afterStatus != http.StatusOK {
		t.Fatalf("GET payout ledger status = %d, want 200", afterStatus)
	}
	if after.Version != settled.Version || after.Status != settled.Status || after.BankReference != settled.BankReference {
		t.Fatalf("duplicate webhook changed ledger: before=%+v after=%+v", settled, after)
	}
}

func assertBankTransferCall(
	t *testing.T,
	call bankCall,
	payoutID,
	expenseID,
	submitterID string,
	amountCents int64,
	currency string,
) {
	t.Helper()
	if call.Method != http.MethodPost || call.Path != "/v1/transfers" {
		t.Fatalf("bank call = %s %s, want POST /v1/transfers", call.Method, call.Path)
	}
	if call.IdempotencyKeyHeader != payoutID {
		t.Fatalf("Idempotency-Key = %q, want %q", call.IdempotencyKeyHeader, payoutID)
	}
	if !strings.Contains(call.ContentType, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", call.ContentType)
	}
	if call.DecodeError != "" {
		t.Fatalf("decode bank body error = %s (body=%s)", call.DecodeError, call.Body)
	}
	if call.Request.PayoutID != payoutID || call.Request.ExpenseID != expenseID ||
		call.Request.SubmitterID != submitterID || call.Request.AmountCents != amountCents ||
		call.Request.Currency != currency {
		t.Fatalf("bank transfer request = %+v, want payout=%s expense=%s submitter=%s amount=%d currency=%s",
			call.Request, payoutID, expenseID, submitterID, amountCents, currency)
	}
}
