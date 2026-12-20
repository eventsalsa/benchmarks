//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensepersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/persistence"
	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
)

func TestExpenseSnapshotCreatedAtVersionFiveAndReplayMatchesSummary(t *testing.T) {
	app := newTestApp(t, false, nil)
	employeeID := newUUID(t)
	approverID := newUUID(t)
	expenseID := newUUID(t)
	ctx := context.Background()

	status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 1000,
		"description": "Snapshot replay",
	})
	if status != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", status)
	}

	lineAmounts := []int64{100, 200, 300, 400}
	for i, amount := range lineAmounts {
		status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/lines", employeeID, "Employee", map[string]any{
			"line_id":      newUUID(t),
			"merchant":     "Merchant " + string(rune('A'+i)),
			"amount_cents": amount,
		})
		if status != http.StatusOK {
			t.Fatalf("add line %d status = %d, want 200", i, status)
		}
	}

	status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", nil)
	if status != http.StatusOK {
		t.Fatalf("approve status = %d, want 200", status)
	}
	app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")

	dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snapshotRows, err := fixturePool.Query(dbCtx, `
		SELECT stream_version, schema_version
		FROM expense.snapshots
		WHERE stream_type = 'expense' AND stream_id = $1
		ORDER BY stream_version
	`, expenseID)
	if err != nil {
		t.Fatalf("query snapshots: %v", err)
	}
	type snapshotRow struct {
		version       int64
		schemaVersion int
	}
	var snapshots []snapshotRow
	for snapshotRows.Next() {
		var row snapshotRow
		if scanErr := snapshotRows.Scan(&row.version, &row.schemaVersion); scanErr != nil {
			snapshotRows.Close()
			t.Fatalf("scan snapshot row: %v", scanErr)
		}
		snapshots = append(snapshots, row)
	}
	if err := snapshotRows.Err(); err != nil {
		snapshotRows.Close()
		t.Fatalf("iterate snapshots: %v", err)
	}
	snapshotRows.Close()
	if len(snapshots) != 1 {
		t.Fatalf("snapshot rows = %d, want 1: %+v", len(snapshots), snapshots)
	}
	if snapshots[0].version != 5 || snapshots[0].schemaVersion != 1 {
		t.Fatalf("snapshot = (%+v), want version=5 schema=1", snapshots[0])
	}

	eventRows, err := fixturePool.Query(dbCtx, `
		SELECT event_type, event_version, payload
		FROM expense.events
		WHERE stream_type = 'expense' AND stream_id = $1
		ORDER BY stream_version
	`, expenseID)
	if err != nil {
		t.Fatalf("query events: %v", err)
	}
	replayed := domain.Initial(expenseID)
	eventCount := 0
	for eventRows.Next() {
		var eventType string
		var eventVersion int
		var payload []byte
		if scanErr := eventRows.Scan(&eventType, &eventVersion, &payload); scanErr != nil {
			eventRows.Close()
			t.Fatalf("scan event row: %v", scanErr)
		}
		event, decodeErr := expensepersistence.FromESEvent(store.PersistedEvent{
			EventType:    eventType,
			EventVersion: eventVersion,
			Payload:      payload,
		})
		if decodeErr != nil {
			eventRows.Close()
			t.Fatalf("decode event %s: %v", eventType, decodeErr)
		}
		replayed = domain.Evolve(replayed, event)
		eventCount++
	}
	if err := eventRows.Err(); err != nil {
		eventRows.Close()
		t.Fatalf("iterate events: %v", err)
	}
	eventRows.Close()
	if eventCount != 6 {
		t.Fatalf("event count = %d, want 6", eventCount)
	}

	status, body := app.do(ctx, http.MethodGet, "/v1/expenses/"+expenseID, employeeID, "Employee", nil)
	if status != http.StatusOK {
		t.Fatalf("get expense status = %d, want 200", status)
	}
	summary := decodeJSONBody[expensequeries.ExpenseSummaryV1](t, body)
	if summary.Status != string(replayed.Status) {
		t.Fatalf("summary status = %q, replay = %q", summary.Status, replayed.Status)
	}
	if summary.TotalCents != replayed.TotalCents {
		t.Fatalf("summary total_cents = %d, replay = %d", summary.TotalCents, replayed.TotalCents)
	}
	if summary.ApproverID != replayed.ApproverID {
		t.Fatalf("summary approver_id = %q, replay = %q", summary.ApproverID, replayed.ApproverID)
	}
	if summary.Description != replayed.Description {
		t.Fatalf("summary description = %q, replay = %q", summary.Description, replayed.Description)
	}
	if summary.Currency != replayed.Currency {
		t.Fatalf("summary currency = %q, replay = %q", summary.Currency, replayed.Currency)
	}
	if summary.EmployeeID != replayed.EmployeeID {
		t.Fatalf("summary employee_id = %q, replay = %q", summary.EmployeeID, replayed.EmployeeID)
	}
	if summary.Version != int64(eventCount) {
		t.Fatalf("summary version = %d, want %d", summary.Version, eventCount)
	}
}

func TestBankPayoutGatewayRetriesOn5xxUntilSecondAttempt(t *testing.T) {
	app := newTestApp(t, false, func(call int, _ *http.Request) (int, string) {
		if call == 1 {
			return http.StatusInternalServerError, `{"error":"temporary bank outage"}`
		}
		return http.StatusOK, `{"bank_reference":"BANK-RETRY-OK"}`
	})
	employeeID := newUUID(t)
	approverID := newUUID(t)
	expenseID := newUUID(t)
	ctx := context.Background()

	status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 500,
		"description": "Retry payout",
	})
	if status != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", status)
	}
	status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", nil)
	if status != http.StatusOK {
		t.Fatalf("approve status = %d, want 200", status)
	}

	reimbursement := app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")
	if reimbursement.BankReference != "BANK-RETRY-OK" {
		t.Fatalf("bank_reference = %q, want BANK-RETRY-OK", reimbursement.BankReference)
	}
	calls := app.bank.callSnapshot()
	if len(calls) != 2 {
		t.Fatalf("bank calls = %d, want 2", len(calls))
	}
	for i, call := range calls {
		if call.IdempotencyKey != expenseID {
			t.Fatalf("call %d idempotency key = %q, want %q", i+1, call.IdempotencyKey, expenseID)
		}
	}
}

func TestAuthFailuresReturn401And403WithoutMutation(t *testing.T) {
	app := newTestApp(t, false, nil)
	employeeID := newUUID(t)
	approverID := newUUID(t)
	expenseID := newUUID(t)
	ctx := context.Background()
	validPayload := map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 1200,
		"description": "Auth probe",
	}

	cases := []struct {
		name    string
		actorID string
		role    string
		want    int
	}{
		{name: "missing actor id", actorID: "", role: "Employee", want: http.StatusUnauthorized},
		{name: "invalid actor id", actorID: "not-a-uuid", role: "Employee", want: http.StatusUnauthorized},
		{name: "missing role", actorID: employeeID, role: "", want: http.StatusUnauthorized},
		{name: "invalid role", actorID: employeeID, role: "Admin", want: http.StatusUnauthorized},
	}
	for _, tc := range cases {
		status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", tc.actorID, tc.role, validPayload)
		if status != tc.want {
			t.Fatalf("%s status = %d, want %d", tc.name, status, tc.want)
		}
	}
	if count := scalarInt(t, `SELECT count(*) FROM expense.events`); count != 0 {
		t.Fatalf("expense events after auth failures = %d, want 0", count)
	}

	status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", employeeID, "Employee", validPayload)
	if status != http.StatusOK {
		t.Fatalf("valid submit status = %d, want 200", status)
	}
	status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", employeeID, "Employee", nil)
	if status != http.StatusForbidden {
		t.Fatalf("employee approve status = %d, want 403", status)
	}
	status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/reject", employeeID, "Employee", map[string]any{"reason": "nope"})
	if status != http.StatusForbidden {
		t.Fatalf("employee reject status = %d, want 403", status)
	}
	status, _ = app.do(ctx, http.MethodPost, "/v1/expenses", approverID, "FinanceApprover", map[string]any{
		"expense_id":  newUUID(t),
		"currency":    "USD",
		"total_cents": 100,
		"description": "wrong role submit",
	})
	if status != http.StatusForbidden {
		t.Fatalf("finance approver submit status = %d, want 403", status)
	}
	status, _ = app.do(ctx, http.MethodGet, "/v1/expenses/"+expenseID, "", "Employee", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET expense status = %d, want 401", status)
	}
	status, _ = app.do(ctx, http.MethodGet, "/v1/reimbursements/"+expenseID, "", "Employee", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET reimbursement status = %d, want 401", status)
	}

	if count := streamEventCount(t, "expense", expenseID); count != 1 {
		t.Fatalf("expense event count = %d, want 1", count)
	}
	if count := scalarInt(t, `SELECT count(*) FROM reimbursement.events`); count != 0 {
		t.Fatalf("reimbursement event count = %d, want 0", count)
	}
	summary := app.waitForExpense(expenseID, employeeID, "Employee", "pending")
	if summary.Version != 1 {
		t.Fatalf("expense version = %d, want 1", summary.Version)
	}
}

func TestParallelAddReceiptLineHandlesOCCConflicts(t *testing.T) {
	app := newTestApp(t, false, nil)
	employeeID := newUUID(t)
	expenseID := newUUID(t)
	ctx := context.Background()

	status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
		"expense_id":  expenseID,
		"currency":    "USD",
		"total_cents": 1000,
		"description": "Parallel lines",
	})
	if status != http.StatusOK {
		t.Fatalf("submit status = %d, want 200", status)
	}

	amounts := []int64{100, 200, 300, 400}
	type result struct {
		index  int
		status int
		body   string
	}
	results := make(chan result, len(amounts))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, amount := range amounts {
		lineID := newUUID(t)
		body, err := json.Marshal(map[string]any{
			"line_id":      lineID,
			"merchant":     "Parallel Merchant",
			"amount_cents": amount,
		})
		if err != nil {
			t.Fatalf("marshal line body: %v", err)
		}
		wg.Add(1)
		go func(index int, requestBody []byte) {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodPost, "/v1/expenses/"+expenseID+"/lines", bytes.NewReader(requestBody))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Actor-ID", employeeID)
			req.Header.Set("X-Actor-Role", "Employee")
			recorder := httptest.NewRecorder()
			app.server.ServeHTTP(recorder, req)
			results <- result{index: index, status: recorder.Code, body: recorder.Body.String()}
		}(i, body)
	}
	close(start)
	wg.Wait()
	close(results)

	for res := range results {
		if res.status != http.StatusOK {
			t.Fatalf("parallel line %d status = %d body=%s, want 200", res.index, res.status, res.body)
		}
	}

	var expectedTotal int64 = 1000
	for _, amount := range amounts {
		expectedTotal += amount
	}
	summary := app.waitForExpense(expenseID, employeeID, "Employee", "pending")
	if summary.TotalCents != expectedTotal {
		t.Fatalf("summary total_cents = %d, want %d", summary.TotalCents, expectedTotal)
	}
	if summary.Version != int64(1+len(amounts)) {
		t.Fatalf("summary version = %d, want %d", summary.Version, 1+len(amounts))
	}
	if count := streamEventCount(t, "expense", expenseID); count != 1+len(amounts) {
		t.Fatalf("event count = %d, want %d", count, 1+len(amounts))
	}
}
