//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	publiceventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/events/v2"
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

func requireApprovedSummary(
	t *testing.T, summary *expensesqueries.ExpenseSummary,
	approverID string, receipts int32, costCenter string,
) {
	t.Helper()
	if summary.GetStatus() != "Approved" || summary.GetApproverId() != approverID ||
		summary.GetReceiptCount() != receipts || summary.GetRejectionReason() != "" ||
		summary.GetCostCenter() != costCenter {
		t.Fatalf("expense summary = status %q approver %q receipts %d rejection %q cost_center %q, want Approved by %s with %d receipts and %s",
			summary.GetStatus(), summary.GetApproverId(), summary.GetReceiptCount(),
			summary.GetRejectionReason(), summary.GetCostCenter(), approverID, receipts, costCenter)
	}
	requireRFC3339(t, "approved_at", summary.GetApprovedAt())
	if summary.GetRejectedAt() != "" {
		t.Fatalf("approved expense rejected_at = %q, want empty", summary.GetRejectedAt())
	}
}

func requireRejectedSummary(t *testing.T, summary *expensesqueries.ExpenseSummary, approverID, reason string) {
	t.Helper()
	if summary.GetStatus() != "Rejected" || summary.GetApproverId() != approverID ||
		summary.GetRejectionReason() != reason || summary.GetApprovedAt() != "" ||
		summary.GetCostCenter() != "GENERAL" {
		t.Fatalf("expense summary = status %q approver %q rejection %q approved_at %q cost_center %q, want Rejected by %s with %q and GENERAL",
			summary.GetStatus(), summary.GetApproverId(), summary.GetRejectionReason(),
			summary.GetApprovedAt(), summary.GetCostCenter(), approverID, reason)
	}
	requireRFC3339(t, "rejected_at", summary.GetRejectedAt())
}

func requirePayoutExecuted(
	t *testing.T, entry *payoutsqueries.PayoutLedgerEntry, gatewayRef, costCenter string,
) {
	t.Helper()
	if entry.GetStatus() != "Executed" || entry.GetGatewayRef() != gatewayRef ||
		entry.GetReason() != "" || entry.GetFailedAt() != "" || entry.GetCostCenter() != costCenter {
		t.Fatalf("payout ledger = status %q ref %q reason %q failed_at %q cost_center %q, want Executed with ref %q and %s",
			entry.GetStatus(), entry.GetGatewayRef(), entry.GetReason(), entry.GetFailedAt(),
			entry.GetCostCenter(), gatewayRef, costCenter)
	}
	requireRFC3339(t, "queued_at", entry.GetQueuedAt())
	requireRFC3339(t, "executed_at", entry.GetExecutedAt())
}

func requirePayoutFailed(
	t *testing.T, entry *payoutsqueries.PayoutLedgerEntry, reason, costCenter string,
) {
	t.Helper()
	if entry.GetStatus() != "Failed" || entry.GetReason() != reason ||
		entry.GetGatewayRef() != "" || entry.GetExecutedAt() != "" ||
		entry.GetCostCenter() != costCenter {
		t.Fatalf("payout ledger = status %q reason %q ref %q executed_at %q cost_center %q, want Failed with reason %q and %s",
			entry.GetStatus(), entry.GetReason(), entry.GetGatewayRef(), entry.GetExecutedAt(),
			entry.GetCostCenter(), reason, costCenter)
	}
	requireRFC3339(t, "queued_at", entry.GetQueuedAt())
	requireRFC3339(t, "failed_at", entry.GetFailedAt())
}

func requireApprovedContract(
	t *testing.T,
	payload []byte,
	expenseID, employeeID, approverID string,
	amountCents int64,
	currency, costCenter string,
) {
	t.Helper()
	contract := &publiceventsv2.ExpenseApproved{}
	if err := proto.Unmarshal(payload, contract); err != nil {
		t.Fatalf("decode ExpenseApproved v2 contract: %v", err)
	}
	if contract.GetExpenseId() != expenseID || contract.GetEmployeeId() != employeeID ||
		contract.GetApproverId() != approverID || contract.GetAmountCents() != amountCents ||
		contract.GetCurrency() != currency || contract.GetCostCenter() != costCenter {
		t.Fatalf("contract = %+v, want expense=%s employee=%s approver=%s amount=%d currency=%s cost_center=%s",
			contract, expenseID, employeeID, approverID, amountCents, currency, costCenter)
	}
	requireRFC3339(t, "contract approved_at", contract.GetApprovedAt())
}
