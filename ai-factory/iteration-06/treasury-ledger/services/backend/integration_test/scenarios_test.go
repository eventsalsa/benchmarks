//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ThreeDotsLabs/watermill/message"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/bootstrap"
	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

func TestScenarioExpenseApprovalAndPayout(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusOK)
	capture := newTopicCapturePublisher(expensespublic.ExpenseApprovedV2Topic)
	app := startTracedAppWith(t, true, gateway.URL(), func(hooks *bootstrap.Hooks) {
		base := hooks.WrapPublisher
		hooks.WrapPublisher = func(pub message.Publisher) message.Publisher {
			return capture.wrap(base(pub))
		}
	})
	client := newAPIClient(startHTTPServer(t, app, "expense-approval-and-payout"))

	expenseID := "exp-approval-1"
	payoutID := "payout-" + expenseID
	requireStatus(t, "submit", client.submitExpense(t, expenseID, "emp-1", 12500, "USD", "Taxi to client"),
		http.StatusNoContent, nil)
	requireStatus(t, "approve",
		client.approveExpenseWithCostCenter(t, expenseID, "mgr-1", "TREASURY-OPS"),
		http.StatusNoContent, nil)
	waitForPayoutLifecycle(t, payoutID, "PayoutExecuted", "Executed")

	requireStatus(t, "duplicate approve",
		client.approveExpenseWithCostCenter(t, expenseID, "mgr-1", "TREASURY-OPS"),
		http.StatusNoContent, nil)
	requireStatus(t, "retry executed payout", client.retryPayout(t, payoutID, "fin-1"), http.StatusNoContent, nil)

	summary := getExpenseSummary(t, client, expenseID)
	requireApprovedSummary(t, summary, "mgr-1", 0, "TREASURY-OPS")
	if summary.GetEmployeeId() != "emp-1" || summary.GetAmountCents() != 12500 ||
		summary.GetCurrency() != "USD" || summary.GetDescription() != "Taxi to client" {
		t.Fatalf("expense summary = %+v", summary)
	}
	entry := getPayoutLedgerEntry(t, client, payoutID)
	requirePayoutExecuted(t, entry, "bank-ref-1", "TREASURY-OPS")
	if entry.GetExpenseId() != expenseID || entry.GetEmployeeId() != "emp-1" ||
		entry.GetAmountCents() != 12500 || entry.GetCurrency() != "USD" {
		t.Fatalf("payout ledger entry = %+v", entry)
	}
	requireApprovedContract(t, capture.waitForPayload(t, journeyWait),
		expenseID, "emp-1", "mgr-1", 12500, "USD", "TREASURY-OPS")

	if calls := gateway.Calls(); calls != 1 {
		t.Fatalf("bank gateway calls = %d, want 1", calls)
	}
	if got := gateway.LastCostCenter(); got != "TREASURY-OPS" {
		t.Fatalf("bank gateway cost_center = %q, want TREASURY-OPS", got)
	}
	queued := queryCount(t,
		`SELECT count(*) FROM payouts.events WHERE stream_id = $1 AND event_type = 'PayoutQueued'`, payoutID)
	if queued != 1 {
		t.Fatalf("PayoutQueued events = %d, want 1", queued)
	}
}

func TestScenarioExpenseReceiptsSnapshot(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusOK)
	tracedApp := startTracedApp(t, true, gateway.URL())
	tracedClient := newAPIClient(startHTTPServer(t, tracedApp, "expense-receipts-snapshot"))

	// Extra receipt attachments use an untraced app sharing the pool so the trace keeps
	// exactly one AttachReceipt flow matching the .choreo scenario.
	untracedApp := startUntracedApp(t, false, gateway.URL(), nil)
	untracedClient := newAPIClient(startHTTPServer(t, untracedApp, ""))

	expenseID := "exp-receipts-1"
	requireStatus(t, "submit", tracedClient.submitExpense(t, expenseID, "emp-1", 8800, "EUR", "Hotel"),
		http.StatusNoContent, nil)
	requireStatus(t, "attach 1", tracedClient.attachReceipt(t, expenseID, "emp-1", "rcpt-1", "a.pdf"),
		http.StatusNoContent, nil)
	requireStatus(t, "attach 2", untracedClient.attachReceipt(t, expenseID, "emp-1", "rcpt-2", "b.pdf"),
		http.StatusNoContent, nil)
	requireStatus(t, "attach 3", untracedClient.attachReceipt(t, expenseID, "emp-1", "rcpt-3", "c.pdf"),
		http.StatusNoContent, nil)
	requireStatus(t, "approve", tracedClient.approveExpense(t, expenseID, "mgr-1"), http.StatusNoContent, nil)

	waitForPayoutLifecycle(t, "payout-"+expenseID, "PayoutExecuted", "Executed")
	assertExpenseSnapshotAtVersion5(t, expenseID)
	summary := getExpenseSummary(t, tracedClient, expenseID)
	requireApprovedSummary(t, summary, "mgr-1", 3, "GENERAL")
	requirePayoutExecuted(t, getPayoutLedgerEntry(t, tracedClient, "payout-"+expenseID),
		"bank-ref-1", "GENERAL")
	if got := gateway.LastCostCenter(); got != "GENERAL" {
		t.Fatalf("bank gateway cost_center = %q, want GENERAL", got)
	}
}

func TestScenarioExpenseRejection(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusOK)
	app := startTracedApp(t, true, gateway.URL())
	client := newAPIClient(startHTTPServer(t, app, "expense-rejection"))

	expenseID := "exp-reject-1"
	requireStatus(t, "submit", client.submitExpense(t, expenseID, "emp-1", 4300, "GBP", "Lunch"),
		http.StatusNoContent, nil)
	requireStatus(t, "reject", client.rejectExpense(t, expenseID, "mgr-1", "Missing receipt"),
		http.StatusNoContent, nil)

	requireRejectedSummary(t, getExpenseSummary(t, client, expenseID), "mgr-1", "Missing receipt")
	if payoutEvents := queryCount(t, `SELECT count(*) FROM payouts.events`); payoutEvents != 0 {
		t.Fatalf("payout events = %d, want 0", payoutEvents)
	}
	if ledgerRows := queryCount(t, `SELECT count(*) FROM payouts.payout_ledger`); ledgerRows != 0 {
		t.Fatalf("payout ledger rows = %d, want 0", ledgerRows)
	}
	if calls := gateway.Calls(); calls != 0 {
		t.Fatalf("bank gateway calls = %d, want 0", calls)
	}
}

func TestScenarioExpenseSelfApprovalRejected(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusOK)
	app := startTracedApp(t, true, gateway.URL())
	client := newAPIClient(startHTTPServer(t, app, "expense-self-approval-rejected"))

	expenseID := "exp-self-1"
	requireStatus(t, "submit", client.submitExpense(t, expenseID, "emp-1", 5000, "USD", "Books"),
		http.StatusNoContent, nil)
	status, body := client.do(t, http.MethodPost, "/expenses/"+expenseID+"/approve",
		rest.RoleApprover, "emp-1", map[string]any{})
	requireStatus(t, "self approval", status, http.StatusForbidden, body)
	if !strings.Contains(string(body), "self-approval forbidden") {
		t.Fatalf("self approval body = %q, want self-approval forbidden", string(body))
	}
	summaryStatus := queryString(t,
		`SELECT status FROM expenses.expense_summaries WHERE expense_id = $1`, expenseID)
	if summaryStatus != "Submitted" {
		t.Fatalf("expense status after refused self-approval = %q, want Submitted", summaryStatus)
	}
	if events := queryCount(t,
		`SELECT count(*) FROM expenses.events WHERE stream_id = $1`, expenseID); events != 1 {
		t.Fatalf("expense events = %d, want 1 (submitted only)", events)
	}
}

func TestScenarioPayoutDeclinedAndRetry(t *testing.T) {
	resetDB(t)
	gateway := newBankGatewayStub(t, http.StatusUnprocessableEntity)
	app := startTracedApp(t, true, gateway.URL())
	client := newAPIClient(startHTTPServer(t, app, "payout-declined-and-retry"))

	expenseID := "exp-declined-1"
	payoutID := "payout-" + expenseID
	requireStatus(t, "submit", client.submitExpense(t, expenseID, "emp-1", 9900, "USD", "Flights"),
		http.StatusNoContent, nil)
	requireStatus(t, "approve", client.approveExpense(t, expenseID, "mgr-1"), http.StatusNoContent, nil)
	waitForPayoutLifecycle(t, payoutID, "PayoutFailed", "Failed")

	requireApprovedSummary(t, getExpenseSummary(t, client, expenseID), "mgr-1", 0, "GENERAL")
	requirePayoutFailed(t, getPayoutLedgerEntry(t, client, payoutID),
		"declined by bank payout gateway", "GENERAL")

	gateway.setStatus(http.StatusOK)
	requireStatus(t, "retry payout", client.retryPayout(t, payoutID, "fin-1"), http.StatusNoContent, nil)
	waitForPayoutLifecycle(t, payoutID, "PayoutExecuted", "Executed")
	requirePayoutExecuted(t, getPayoutLedgerEntry(t, client, payoutID), "bank-ref-1", "GENERAL")
	if calls := gateway.Calls(); calls < 2 {
		t.Fatalf("bank gateway calls = %d, want at least 2 (decline + retry)", calls)
	}
}
