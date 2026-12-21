//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain"
	deliveryhttp "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/delivery/http"
)

func TestScenarioExpenseAttachNoop(t *testing.T) {
	env := newTestEnv(t, true)
	flow := "expense-attach-noop"
	expenseID := "exp-noop-1"

	status, body := env.submitExpense(t, flow, "emp-1", expenseID, "Airport taxi", 4200, "USD")
	requireStatus(t, status, http.StatusCreated, body)

	status, body = env.attachReceipt(t, flow, "emp-1", expenseID, "rcpt-1", "s3://receipts/1")
	requireStatus(t, status, http.StatusOK, body)

	status, body = env.attachReceipt(t, flow, "emp-1", expenseID, "rcpt-1", "s3://receipts/1")
	requireStatus(t, status, http.StatusOK, body)

	summary, summaryStatus := env.getExpenseSummary(t, expenseID)
	if summaryStatus != http.StatusOK {
		t.Fatalf("GET expense status = %d, want 200", summaryStatus)
	}
	if summary.Status != string(domain.StatusSubmitted) || summary.ReceiptCount != 1 || summary.Version != 2 {
		t.Fatalf("unexpected summary after noop attach: %+v", summary)
	}
}

func TestScenarioExpenseRejectedByManager(t *testing.T) {
	env := newTestEnv(t, true)
	flow := "expense-rejected-by-manager"
	expenseID := "exp-rejected-1"

	status, body := env.submitExpense(t, flow, "emp-1", expenseID, "Hotel", 18000, "USD")
	requireStatus(t, status, http.StatusCreated, body)

	status, body = env.rejectExpense(t, flow, "mgr-1", expenseID, "missing itemized receipt")
	requireStatus(t, status, http.StatusOK, body)

	status, body = env.attachReceipt(t, flow, "emp-1", expenseID, "rcpt-late", "s3://receipts/late")
	requireStatus(t, status, http.StatusConflict, body)

	summary, summaryStatus := env.getExpenseSummary(t, expenseID)
	if summaryStatus != http.StatusOK {
		t.Fatalf("GET expense status = %d, want 200", summaryStatus)
	}
	if summary.Status != string(domain.StatusRejected) || summary.ApproverID != "mgr-1" ||
		summary.RejectionReason != "missing itemized receipt" || summary.Version != 2 {
		t.Fatalf("unexpected rejected summary: %+v", summary)
	}
}

func TestScenarioExpenseSelfApprovalRejected(t *testing.T) {
	env := newTestEnv(t, true)
	flow := "expense-self-approval-rejected"
	expenseID := "exp-self-1"

	status, body := env.submitExpense(t, flow, "emp-self", expenseID, "Conference", 30000, "EUR")
	requireStatus(t, status, http.StatusCreated, body)

	status, body = env.approveExpense(t, flow, "emp-self", expenseID)
	requireStatus(t, status, http.StatusForbidden, body)

	summary, summaryStatus := env.getExpenseSummary(t, expenseID)
	if summaryStatus != http.StatusOK {
		t.Fatalf("GET expense status = %d, want 200", summaryStatus)
	}
	if summary.Status != string(domain.StatusSubmitted) || summary.Version != 1 {
		t.Fatalf("unexpected summary after self-approval rejection: %+v", summary)
	}
}

func TestSnapshotEveryFiveEvents(t *testing.T) {
	env := newTestEnv(t, false)
	expenseID := "exp-snapshot-1"

	status, body := env.submitExpense(t, "", "emp-1", expenseID, "Team offsite", 75000, "USD")
	requireStatus(t, status, http.StatusCreated, body)

	for _, receiptID := range []string{"rcpt-1", "rcpt-2", "rcpt-3", "rcpt-4"} {
		status, body = env.attachReceipt(t, "", "emp-1", expenseID, receiptID, "s3://receipts/"+receiptID)
		requireStatus(t, status, http.StatusOK, body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var streamVersion, schemaVersion int64
	err := adminPool.QueryRow(ctx, `
		SELECT stream_version, schema_version
		FROM expenses.snapshots
		WHERE stream_type = $1 AND stream_id = $2
		ORDER BY stream_version DESC
		LIMIT 1`, "Expense", expenseID).Scan(&streamVersion, &schemaVersion)
	if err != nil {
		t.Fatalf("query expenses.snapshots: %v", err)
	}
	if streamVersion != 5 || schemaVersion != 1 {
		t.Fatalf("snapshot = (version=%d, schema=%d), want (5, 1)", streamVersion, schemaVersion)
	}
}

func TestHTTPAuth401And403(t *testing.T) {
	env := newTestEnv(t, false)
	expenseID := "exp-auth-1"
	payload := expenseRequest{
		ExpenseID:   expenseID,
		Title:       "Auth probe",
		AmountCents: 1000,
		Currency:    "USD",
	}

	status, body := env.do(t, http.MethodPost, "/expenses", nil, payload)
	requireStatus(t, status, http.StatusUnauthorized, body)

	status, body = env.do(t, http.MethodPost, "/expenses", map[string]string{
		"X-Actor-ID":   "emp-1",
		"X-Actor-Role": "superuser",
	}, payload)
	requireStatus(t, status, http.StatusUnauthorized, body)

	status, body = env.do(t, http.MethodGet, "/expenses", nil, nil)
	requireStatus(t, status, http.StatusUnauthorized, body)

	status, body = env.submitExpense(t, "", "emp-1", expenseID, "Auth probe", 1000, "USD")
	requireStatus(t, status, http.StatusCreated, body)

	status, body = env.approveExpense(t, "", "emp-1", expenseID)
	requireStatus(t, status, http.StatusForbidden, body)

	summary, summaryStatus := env.getExpenseSummary(t, expenseID)
	if summaryStatus != http.StatusOK {
		t.Fatalf("GET expense status = %d, want 200", summaryStatus)
	}
	if summary.Status != string(domain.StatusSubmitted) || summary.Version != 1 {
		t.Fatalf("unexpected summary after forbidden approval: %+v", summary)
	}
}

func TestParallelApproveRejectOptimisticConcurrency(t *testing.T) {
	env := newTestEnv(t, false)
	expenseID := "exp-occ-1"

	status, body := env.submitExpense(t, "", "emp-1", expenseID, "OCC race", 5000, "USD")
	requireStatus(t, status, http.StatusCreated, body)

	approveReq, err := http.NewRequest(http.MethodPost, env.server.URL+"/expenses/"+expenseID+"/approve", nil)
	if err != nil {
		t.Fatalf("build approve request: %v", err)
	}
	for key, value := range actorHeaders(deliveryhttp.RoleManager, "mgr-approve", "") {
		approveReq.Header.Set(key, value)
	}

	rejectBody, err := json.Marshal(rejectRequest{Reason: "duplicate"})
	if err != nil {
		t.Fatalf("marshal reject body: %v", err)
	}
	rejectReq, err := http.NewRequest(http.MethodPost, env.server.URL+"/expenses/"+expenseID+"/reject", bytes.NewReader(rejectBody))
	if err != nil {
		t.Fatalf("build reject request: %v", err)
	}
	rejectReq.Header.Set("Content-Type", "application/json")
	for key, value := range actorHeaders(deliveryhttp.RoleManager, "mgr-reject", "") {
		rejectReq.Header.Set(key, value)
	}

	start := make(chan struct{})
	results := make(chan int, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		statusCode, reqErr := executeStatus(env.client, approveReq)
		if reqErr != nil {
			errs <- reqErr
			return
		}
		results <- statusCode
	}()
	go func() {
		defer wg.Done()
		<-start
		statusCode, reqErr := executeStatus(env.client, rejectReq)
		if reqErr != nil {
			errs <- reqErr
			return
		}
		results <- statusCode
	}()
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for reqErr := range errs {
		t.Fatalf("parallel request failed: %v", reqErr)
	}

	var statuses []int
	for statusCode := range results {
		statuses = append(statuses, statusCode)
	}
	sort.Ints(statuses)
	if len(statuses) != 2 || statuses[0] != http.StatusOK || statuses[1] != http.StatusConflict {
		t.Fatalf("parallel statuses = %v, want [200 409]", statuses)
	}

	summary, summaryStatus := env.getExpenseSummary(t, expenseID)
	if summaryStatus != http.StatusOK {
		t.Fatalf("GET expense status = %d, want 200", summaryStatus)
	}
	if summary.Status != string(domain.StatusApproved) && summary.Status != string(domain.StatusRejected) {
		t.Fatalf("unexpected final status: %+v", summary)
	}
	if summary.Version != 2 {
		t.Fatalf("final version = %d, want 2", summary.Version)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var decisionCount int
	err = adminPool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM expenses.events
		WHERE stream_type = 'Expense' AND stream_id = $1
			AND event_type IN ('ExpenseApproved', 'ExpenseRejected')`, expenseID).Scan(&decisionCount)
	if err != nil {
		t.Fatalf("count decision events: %v", err)
	}
	if decisionCount != 1 {
		t.Fatalf("decision event count = %d, want 1", decisionCount)
	}
}

func executeStatus(client *http.Client, req *http.Request) (int, error) {
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}
