//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	publicevents "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/events"
	expensesqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/queries"
	payoutsqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/queries"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

func getExpenseSummary(t *testing.T, client *apiClient, expenseID string) *expensesqueries.ExpenseSummary {
	t.Helper()
	status, body := client.do(t, http.MethodGet, "/expenses/"+expenseID, rest.RoleEmployee, "emp-1", nil)
	requireStatus(t, "get expense "+expenseID, status, http.StatusOK, body)
	summary := &expensesqueries.ExpenseSummary{}
	if err := protojson.Unmarshal(body, summary); err != nil {
		t.Fatalf("decode expense summary %s: %v (body: %s)", expenseID, err, string(body))
	}
	return summary
}

func getPayoutLedgerEntry(t *testing.T, client *apiClient, payoutID string) *payoutsqueries.PayoutLedgerEntry {
	t.Helper()
	status, body := client.do(t, http.MethodGet, "/payouts/"+payoutID, rest.RoleFinanceOperator, "fin-1", nil)
	requireStatus(t, "get payout "+payoutID, status, http.StatusOK, body)
	entry := &payoutsqueries.PayoutLedgerEntry{}
	if err := protojson.Unmarshal(body, entry); err != nil {
		t.Fatalf("decode payout ledger entry %s: %v (body: %s)", payoutID, err, string(body))
	}
	return entry
}

func requireRFC3339(t *testing.T, label, value string) {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil || parsed.IsZero() {
		t.Fatalf("%s = %q, want RFC3339 timestamp (err=%v)", label, value, err)
	}
}

func requireApprovedSummary(t *testing.T, summary *expensesqueries.ExpenseSummary, approverID string, receipts int32) {
	t.Helper()
	if summary.GetStatus() != "Approved" || summary.GetApproverId() != approverID ||
		summary.GetReceiptCount() != receipts || summary.GetRejectionReason() != "" {
		t.Fatalf("expense summary = status %q approver %q receipts %d rejection %q, want Approved by %s with %d receipts",
			summary.GetStatus(), summary.GetApproverId(), summary.GetReceiptCount(),
			summary.GetRejectionReason(), approverID, receipts)
	}
	requireRFC3339(t, "approved_at", summary.GetApprovedAt())
	if summary.GetRejectedAt() != "" {
		t.Fatalf("approved expense rejected_at = %q, want empty", summary.GetRejectedAt())
	}
}

func requireRejectedSummary(t *testing.T, summary *expensesqueries.ExpenseSummary, approverID, reason string) {
	t.Helper()
	if summary.GetStatus() != "Rejected" || summary.GetApproverId() != approverID ||
		summary.GetRejectionReason() != reason || summary.GetApprovedAt() != "" {
		t.Fatalf("expense summary = status %q approver %q rejection %q approved_at %q, want Rejected by %s with %q",
			summary.GetStatus(), summary.GetApproverId(), summary.GetRejectionReason(),
			summary.GetApprovedAt(), approverID, reason)
	}
	requireRFC3339(t, "rejected_at", summary.GetRejectedAt())
}

func requirePayoutExecuted(t *testing.T, entry *payoutsqueries.PayoutLedgerEntry, gatewayRef string) {
	t.Helper()
	if entry.GetStatus() != "Executed" || entry.GetGatewayRef() != gatewayRef ||
		entry.GetReason() != "" || entry.GetFailedAt() != "" {
		t.Fatalf("payout ledger = status %q ref %q reason %q failed_at %q, want Executed with ref %q",
			entry.GetStatus(), entry.GetGatewayRef(), entry.GetReason(), entry.GetFailedAt(), gatewayRef)
	}
	requireRFC3339(t, "queued_at", entry.GetQueuedAt())
	requireRFC3339(t, "executed_at", entry.GetExecutedAt())
}

func requirePayoutFailed(t *testing.T, entry *payoutsqueries.PayoutLedgerEntry, reason string) {
	t.Helper()
	if entry.GetStatus() != "Failed" || entry.GetReason() != reason ||
		entry.GetGatewayRef() != "" || entry.GetExecutedAt() != "" {
		t.Fatalf("payout ledger = status %q reason %q ref %q executed_at %q, want Failed with reason %q",
			entry.GetStatus(), entry.GetReason(), entry.GetGatewayRef(), entry.GetExecutedAt(), reason)
	}
	requireRFC3339(t, "queued_at", entry.GetQueuedAt())
	requireRFC3339(t, "failed_at", entry.GetFailedAt())
}

func requireApprovedContract(
	t *testing.T,
	payload []byte,
	expenseID, employeeID, approverID string,
	amountCents int64,
	currency string,
) {
	t.Helper()
	contract := &publicevents.ExpenseApproved{}
	if err := proto.Unmarshal(payload, contract); err != nil {
		t.Fatalf("decode ExpenseApproved contract: %v", err)
	}
	if contract.GetExpenseId() != expenseID || contract.GetEmployeeId() != employeeID ||
		contract.GetApproverId() != approverID || contract.GetAmountCents() != amountCents ||
		contract.GetCurrency() != currency {
		t.Fatalf("contract = %+v, want expense=%s employee=%s approver=%s amount=%d currency=%s",
			contract, expenseID, employeeID, approverID, amountCents, currency)
	}
	requireRFC3339(t, "contract approved_at", contract.GetApprovedAt())
}
