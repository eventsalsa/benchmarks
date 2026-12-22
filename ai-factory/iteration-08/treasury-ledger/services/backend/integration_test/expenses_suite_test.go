//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	expensesqueries "treasury-ledger/backend/internal/component/expenses/public/queries"
)

func TestExpenseAttachReceiptNoop(t *testing.T) {
	env := newTestEnv(t)
	flow := flowContext("expense-attach-receipt-noop")

	const expenseID = "exp-attach-noop"
	submitted := env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, 5000, "team lunch")
	if submitted.Status != "submitted" {
		t.Fatalf("submitted status = %q, want submitted", submitted.Status)
	}

	attached := env.attachReceiptHTTP(t, flow, tokenEmployee, expenseID, "rcpt-1", "s3://receipts/rcpt-1.pdf")
	if len(attached.ReceiptIDs) != 1 || attached.ReceiptIDs[0] != "rcpt-1" {
		t.Fatalf("receipt_ids = %#v, want [rcpt-1]", attached.ReceiptIDs)
	}

	// Re-attaching the same receipt is an idempotent noop.
	noop := env.attachReceiptHTTP(t, flow, tokenEmployee, expenseID, "rcpt-1", "s3://receipts/rcpt-1.pdf")
	if len(noop.ReceiptIDs) != 1 || noop.ReceiptIDs[0] != "rcpt-1" {
		t.Fatalf("noop receipt_ids = %#v, want [rcpt-1]", noop.ReceiptIDs)
	}
	if got := env.eventCount(t, "expenses", "ReceiptAttached", expenseID); got != 1 {
		t.Fatalf("ReceiptAttached events = %d, want 1", got)
	}

	readBack := env.expenseSummary(t, expenseID)
	if len(readBack.ReceiptIDs) != 1 || readBack.ReceiptIDs[0] != "rcpt-1" {
		t.Fatalf("summary receipt_ids = %#v, want [rcpt-1]", readBack.ReceiptIDs)
	}
}

func TestExpenseRejected(t *testing.T) {
	env := newTestEnv(t)
	flow := flowContext("expense-rejected")

	const expenseID = "exp-rejected"
	env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, 5000, "duplicate claim")
	rejected := env.rejectExpenseHTTP(t, flow, tokenManager, expenseID, userMgr1, "duplicate claim")

	if rejected.Status != "rejected" || rejected.ApproverID != userMgr1 || rejected.Reason != "duplicate claim" {
		t.Fatalf("unexpected rejected summary: %+v", rejected)
	}
	if got := env.eventCount(t, "expenses", "ExpenseSubmitted", expenseID); got != 1 {
		t.Fatalf("ExpenseSubmitted events = %d, want 1", got)
	}
	if got := env.eventCount(t, "expenses", "ExpenseRejected", expenseID); got != 1 {
		t.Fatalf("ExpenseRejected events = %d, want 1", got)
	}
}

func TestExpenseSelfApprovalRejected(t *testing.T) {
	env := newTestEnv(t)
	flow := flowContext("expense-self-approval-rejected")

	const expenseID = "exp-self-approval"
	env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, 5000, "self approval attempt")

	// Manager-role token whose principal ID equals the submitter hits the domain
	// self-approval sentinel rather than the edge role check.
	res := env.doJSON(t, flow, http.MethodPost, "/api/v1/expenses/"+expenseID+"/approve", tokenManagerEmp1, map[string]any{
		"approver_id": userEmp1,
	})
	requireStatus(t, res, http.StatusForbidden)

	readBack := env.expenseSummary(t, expenseID)
	if readBack.Status != "submitted" {
		t.Fatalf("status = %q, want submitted", readBack.Status)
	}
	if got := env.eventCount(t, "expenses", "ExpenseApproved", expenseID); got != 0 {
		t.Fatalf("ExpenseApproved events = %d, want 0", got)
	}
}

func TestExpenseDuplicateSubmitNoop(t *testing.T) {
	env := newTestEnv(t)
	flow := flowContext("expense-duplicate-submit-noop")

	const expenseID = "exp-duplicate"
	first := env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, 5000, "taxi fare")
	second := env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, 5000, "taxi fare")
	if first.Status != "submitted" || second.Status != "submitted" {
		t.Fatalf("submit statuses = %q, %q; want submitted", first.Status, second.Status)
	}
	if got := env.eventCount(t, "expenses", "ExpenseSubmitted", expenseID); got != 1 {
		t.Fatalf("ExpenseSubmitted events = %d, want 1", got)
	}
	if got := env.streamEventCount(t, "expenses", expenseID); got != 1 {
		t.Fatalf("total stream events = %d, want 1", got)
	}
}

func TestExpenseReceiptRequiredRejected(t *testing.T) {
	env := newTestEnv(t)
	flow := flowContext("expense-receipt-required-rejected")

	const expenseID = "exp-receipt-required"
	env.submitExpenseHTTP(t, flow, tokenEmployee, expenseID, userEmp1, 10001, "flight booking")

	res := env.doJSON(t, flow, http.MethodPost, "/api/v1/expenses/"+expenseID+"/approve", tokenManager, map[string]any{
		"approver_id": userMgr1,
	})
	requireStatus(t, res, http.StatusUnprocessableEntity)

	readBack := env.expenseSummary(t, expenseID)
	if readBack.Status != "submitted" {
		t.Fatalf("status = %q, want submitted", readBack.Status)
	}
	if got := env.eventCount(t, "expenses", "ExpenseApproved", expenseID); got != 0 {
		t.Fatalf("ExpenseApproved events = %d, want 0", got)
	}
}

func TestExpenseSummaryReadYourWritesAndSnapshot(t *testing.T) {
	env := newTestEnv(t)
	nodesBefore := env.recorderNodeCount()
	ctx := context.Background()

	const expenseID = "exp-read-your-writes"
	submitted := env.submitExpenseHTTP(t, ctx, tokenEmployee, expenseID, userEmp1, 25000, "conference travel")
	if submitted.Status != "submitted" || len(submitted.ReceiptIDs) != 0 {
		t.Fatalf("unexpected submitted summary: %+v", submitted)
	}
	immediate := env.expenseSummary(t, expenseID)
	if immediate.Status != "submitted" || immediate.AmountCents != 25000 || len(immediate.ReceiptIDs) != 0 {
		t.Fatalf("read-your-writes summary mismatch: %+v", immediate)
	}

	for i := 1; i <= 4; i++ {
		receiptID := "rcpt-seq-" + strconv.Itoa(i)
		attached := env.attachReceiptHTTP(t, ctx, tokenEmployee, expenseID, receiptID, "s3://receipts/"+receiptID+".pdf")
		if len(attached.ReceiptIDs) != i {
			t.Fatalf("attach %d receipt_ids = %#v, want %d entries", i, attached.ReceiptIDs, i)
		}
		readBack := env.expenseSummary(t, expenseID)
		if len(readBack.ReceiptIDs) != i {
			t.Fatalf("read-your-writes receipt_ids after attach %d = %#v", i, readBack.ReceiptIDs)
		}

		queryCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var inlineCount int
		err := testPool.QueryRow(
			queryCtx,
			`SELECT cardinality(receipt_ids) FROM expenses.expense_summaries WHERE expense_id = $1`,
			expenseID,
		).Scan(&inlineCount)
		cancel()
		if err != nil {
			t.Fatalf("query inline summary after attach %d: %v", i, err)
		}
		if inlineCount != i {
			t.Fatalf("inline projection receipt count after attach %d = %d", i, inlineCount)
		}
	}

	if got := env.streamEventCount(t, "expenses", expenseID); got != 5 {
		t.Fatalf("committed Expense events = %d, want 5", got)
	}

	snapshotCtx, snapshotCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer snapshotCancel()
	var snapshotCount int
	if err := testPool.QueryRow(
		snapshotCtx,
		`SELECT COUNT(*) FROM expenses.snapshots WHERE stream_type = 'Expense' AND stream_id = $1`,
		expenseID,
	).Scan(&snapshotCount); err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if snapshotCount != 1 {
		t.Fatalf("expenses.snapshots rows = %d, want 1 after 5 committed events", snapshotCount)
	}
	var snapshotVersion int64
	if err := testPool.QueryRow(
		snapshotCtx,
		`SELECT stream_version FROM expenses.snapshots WHERE stream_type = 'Expense' AND stream_id = $1`,
		expenseID,
	).Scan(&snapshotVersion); err != nil {
		t.Fatalf("read snapshot version: %v", err)
	}
	if snapshotVersion != 5 {
		t.Fatalf("snapshot stream_version = %d, want 5", snapshotVersion)
	}

	var storedStatus string
	var storedReceipts int
	if err := testPool.QueryRow(
		snapshotCtx,
		`SELECT status, cardinality(receipt_ids) FROM expenses.expense_summaries WHERE expense_id = $1`,
		expenseID,
	).Scan(&storedStatus, &storedReceipts); err != nil {
		t.Fatalf("read stored summary: %v", err)
	}
	if storedStatus != "submitted" || storedReceipts != 4 {
		t.Fatalf("stored summary status=%q receipts=%d, want submitted/4", storedStatus, storedReceipts)
	}

	if got := env.recorderNodeCount(); got != nodesBefore {
		t.Fatalf("untraced expense flow added %d trace nodes", got-nodesBefore)
	}
}

func TestExpenseBearerAuthChecks(t *testing.T) {
	env := newTestEnv(t)
	nodesBefore := env.recorderNodeCount()
	ctx := context.Background()

	submitPayload := map[string]any{
		"expense_id":   "exp-auth",
		"submitter_id": userEmp1,
		"amount_cents": 5000,
		"description":  "auth check",
	}

	requireStatus(t, env.doJSON(t, ctx, http.MethodPost, "/api/v1/expenses", "", submitPayload), http.StatusUnauthorized)
	requireStatus(t, env.doJSON(t, ctx, http.MethodPost, "/api/v1/expenses", "invalid-token", submitPayload), http.StatusUnauthorized)
	requireStatus(t, env.doJSON(t, ctx, http.MethodPost, "/api/v1/expenses", tokenManager, submitPayload), http.StatusForbidden)

	submitted := env.submitExpenseHTTP(t, ctx, tokenEmployee, "exp-auth", userEmp1, 5000, "auth check")
	if submitted.Status != "submitted" {
		t.Fatalf("submitted status = %q, want submitted", submitted.Status)
	}

	approvePayload := map[string]any{"approver_id": userMgr1}
	approvePath := "/api/v1/expenses/exp-auth/approve"
	requireStatus(t, env.doJSON(t, ctx, http.MethodPost, approvePath, tokenEmployee, approvePayload), http.StatusForbidden)

	requireStatus(t, env.doJSON(t, ctx, http.MethodGet, "/api/v1/expenses/exp-auth", "", nil), http.StatusUnauthorized)
	requireStatus(t, env.doJSON(t, ctx, http.MethodGet, "/api/v1/expenses/exp-auth", "invalid-token", nil), http.StatusUnauthorized)
	requireStatus(t, env.doJSON(t, ctx, http.MethodGet, "/api/v1/expenses", "", nil), http.StatusUnauthorized)

	res := env.doJSON(t, ctx, http.MethodGet, "/api/v1/expenses/exp-auth", tokenEmployee, nil)
	requireStatus(t, res, http.StatusOK)
	var summary expensesqueries.ExpenseSummary
	res.decode(t, &summary)
	if summary.ExpenseID != "exp-auth" || summary.Status != "submitted" {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	if got := env.recorderNodeCount(); got != nodesBefore {
		t.Fatalf("untraced auth checks added %d trace nodes", got-nodesBefore)
	}
}
