//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensev1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	expensev2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v2"
	expensepersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/persistence"
	expenseprojections "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/projections"
	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
	reimbursementv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
	reimbursementv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v2"
	reimbursementpersistence "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/persistence"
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

	status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", map[string]any{
		"cost_center": "CC-ENG-100",
	})
	if status != http.StatusOK {
		t.Fatalf("approve status = %d, want 200", status)
	}
	reimbursement := app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")
	if reimbursement.CostCenter != "CC-ENG-100" {
		t.Fatalf("reimbursement cost_center = %q, want CC-ENG-100", reimbursement.CostCenter)
	}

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
	if snapshots[0].version != 5 || snapshots[0].schemaVersion != 2 {
		t.Fatalf("snapshot = (%+v), want version=5 schema=2", snapshots[0])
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
	if summary.CostCenter != "CC-ENG-100" || summary.CostCenter != replayed.CostCenter {
		t.Fatalf("summary cost_center = %q, replay = %q, want CC-ENG-100", summary.CostCenter, replayed.CostCenter)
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
	status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", map[string]any{
		"cost_center": "CC-ENG-100",
	})
	if status != http.StatusOK {
		t.Fatalf("approve status = %d, want 200", status)
	}

	reimbursement := app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")
	if reimbursement.CostCenter != "CC-ENG-100" {
		t.Fatalf("reimbursement cost_center = %q, want CC-ENG-100", reimbursement.CostCenter)
	}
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

func TestHistoricalSnapshotAndEventUpcastsValidationAndCausation(t *testing.T) {
	t.Run("schema version 1 approved snapshot upcasts cost center", func(t *testing.T) {
		app := newTestApp(t, false, nil)
		employeeID := newUUID(t)
		approverID := newUUID(t)
		expenseID := newUUID(t)
		ctx := context.Background()

		status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
			"expense_id":  expenseID,
			"currency":    "USD",
			"total_cents": 1000,
			"description": "Snapshot upcast seed",
		})
		if status != http.StatusOK {
			t.Fatalf("submit status = %d, want 200", status)
		}
		for _, amount := range []int64{100, 200, 300} {
			status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/lines", employeeID, "Employee", map[string]any{
				"line_id":      newUUID(t),
				"merchant":     "Upcast Merchant",
				"amount_cents": amount,
			})
			if status != http.StatusOK {
				t.Fatalf("add line status = %d, want 200", status)
			}
		}
		status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", map[string]any{
			"cost_center": "CC-ENG-100",
		})
		if status != http.StatusOK {
			t.Fatalf("approve status = %d, want 200", status)
		}
		app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")
		if events := streamEventCount(t, "expense", expenseID); events != 5 {
			t.Fatalf("expense event count = %d, want 5", events)
		}

		dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := fixturePool.Exec(dbCtx, `
			DELETE FROM expense.snapshots
			WHERE stream_type = 'expense' AND stream_id = $1
		`, expenseID); err != nil {
			t.Fatalf("delete snapshots: %v", err)
		}
		legacySnapshot, err := json.Marshal(map[string]any{
			"id":                  expenseID,
			"employee_id":         employeeID,
			"currency":            "USD",
			"description":         "Snapshot upcast seed",
			"initial_total_cents": 1000,
			"total_cents":         1600,
			"status":              "approved",
			"approver_id":         approverID,
			"approved_at":         time.Now().UTC().Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatalf("marshal schema version 1 snapshot: %v", err)
		}
		if _, err := fixturePool.Exec(dbCtx, `
			INSERT INTO expense.snapshots (stream_type, stream_id, stream_version, schema_version, payload)
			VALUES ('expense', $1, 5, 1, $2)
		`, expenseID, legacySnapshot); err != nil {
			t.Fatalf("insert schema version 1 snapshot: %v", err)
		}

		eventStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
			storepostgres.WithEventsTable("expense.events"),
			storepostgres.WithStreamHeadsTable("expense.stream_heads"),
		))
		repo, err := expensepersistence.NewRepository(fixturePool, eventStore, expenseprojections.NewExpenseSummaries())
		if err != nil {
			t.Fatalf("new expense repository: %v", err)
		}
		var loaded domain.State
		handler := persistence.MustNewCommandHandler[domain.State, any, struct{}](
			repo.Adapter(),
			func(struct{}) string { return expenseID },
			func(state domain.State, _ struct{}) ([]any, error) {
				loaded = state
				return nil, nil
			},
		)
		if err := handler.Handle(dbCtx, struct{}{}); err != nil {
			t.Fatalf("load expense from upcast snapshot: %v", err)
		}
		if loaded.CostCenter != "UNASSIGNED" {
			t.Fatalf("loaded cost_center = %q, want UNASSIGNED", loaded.CostCenter)
		}
		if loaded.Status != domain.StatusApproved || loaded.ID != expenseID || loaded.ApproverID != approverID {
			t.Fatalf("unexpected loaded state: %+v", loaded)
		}
	})

	t.Run("historical v1 events decode to v2 with default cost center", func(t *testing.T) {
		resetDatabase(t)
		dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		occurredAt := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)

		expensePayload, err := json.Marshal(expensev1.ExpenseApproved{
			ExpenseID:  "exp-legacy",
			EmployeeID: "emp-legacy",
			ApproverID: "fin-legacy",
			Currency:   "USD",
			TotalCents: 2500,
			ApprovedAt: occurredAt,
		})
		if err != nil {
			t.Fatalf("marshal v1 ExpenseApproved: %v", err)
		}
		expenseEventID := uuid.New()
		if _, err := fixturePool.Exec(dbCtx, `
			INSERT INTO expense.events (
				stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata
			) VALUES ('expense', $1, 1, $2, 'ExpenseApproved', 1, $3, '{}'::jsonb)
		`, "exp-legacy", expenseEventID, expensePayload); err != nil {
			t.Fatalf("insert historical expense event: %v", err)
		}
		var (
			expenseEventType    string
			expenseEventVersion int
			expenseEventPayload []byte
		)
		if err := fixturePool.QueryRow(dbCtx, `
			SELECT event_type, event_version, payload
			FROM expense.events
			WHERE event_id = $1
		`, expenseEventID).Scan(&expenseEventType, &expenseEventVersion, &expenseEventPayload); err != nil {
			t.Fatalf("query historical expense event: %v", err)
		}
		decodedExpense, err := expensepersistence.FromESEventAs[any](store.PersistedEvent{
			EventType:    expenseEventType,
			EventVersion: expenseEventVersion,
			Payload:      expenseEventPayload,
		})
		if err != nil {
			t.Fatalf("decode historical ExpenseApproved: %v", err)
		}
		expenseApproved, ok := decodedExpense.(expensev2.ExpenseApproved)
		if !ok {
			t.Fatalf("decoded historical ExpenseApproved type = %T, want v2.ExpenseApproved", decodedExpense)
		}
		if expenseApproved.CostCenter != "UNASSIGNED" {
			t.Fatalf("historical ExpenseApproved cost_center = %q, want UNASSIGNED", expenseApproved.CostCenter)
		}

		payoutPayload, err := json.Marshal(reimbursementv1.PayoutRequested{
			ReimbursementID: "exp-legacy",
			ExpenseID:       "exp-legacy",
			EmployeeID:      "emp-legacy",
			Currency:        "USD",
			AmountCents:     2500,
			RequestedAt:     occurredAt,
		})
		if err != nil {
			t.Fatalf("marshal v1 PayoutRequested: %v", err)
		}
		payoutEventID := uuid.New()
		if _, err := fixturePool.Exec(dbCtx, `
			INSERT INTO reimbursement.events (
				stream_type, stream_id, stream_version, event_id, event_type, event_version, payload, metadata
			) VALUES ('reimbursement', $1, 1, $2, 'PayoutRequested', 1, $3, '{}'::jsonb)
		`, "exp-legacy", payoutEventID, payoutPayload); err != nil {
			t.Fatalf("insert historical reimbursement event: %v", err)
		}
		var (
			payoutEventType    string
			payoutEventVersion int
			payoutEventPayload []byte
		)
		if err := fixturePool.QueryRow(dbCtx, `
			SELECT event_type, event_version, payload
			FROM reimbursement.events
			WHERE event_id = $1
		`, payoutEventID).Scan(&payoutEventType, &payoutEventVersion, &payoutEventPayload); err != nil {
			t.Fatalf("query historical reimbursement event: %v", err)
		}
		decodedPayout, err := reimbursementpersistence.FromESEventAs[any](store.PersistedEvent{
			EventType:    payoutEventType,
			EventVersion: payoutEventVersion,
			Payload:      payoutEventPayload,
		})
		if err != nil {
			t.Fatalf("decode historical PayoutRequested: %v", err)
		}
		payoutRequested, ok := decodedPayout.(reimbursementv2.PayoutRequested)
		if !ok {
			t.Fatalf("decoded historical PayoutRequested type = %T, want v2.PayoutRequested", decodedPayout)
		}
		if payoutRequested.CostCenter != "UNASSIGNED" {
			t.Fatalf("historical PayoutRequested cost_center = %q, want UNASSIGNED", payoutRequested.CostCenter)
		}
	})

	t.Run("approve rejects missing or invalid cost center with 422", func(t *testing.T) {
		app := newTestApp(t, false, nil)
		employeeID := newUUID(t)
		approverID := newUUID(t)
		expenseID := newUUID(t)
		ctx := context.Background()

		status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
			"expense_id":  expenseID,
			"currency":    "USD",
			"total_cents": 700,
			"description": "Cost center validation",
		})
		if status != http.StatusOK {
			t.Fatalf("submit status = %d, want 200", status)
		}

		cases := []struct {
			name string
			body any
		}{
			{name: "missing body", body: nil},
			{name: "missing field", body: map[string]any{}},
			{name: "empty value", body: map[string]any{"cost_center": ""}},
			{name: "whitespace only", body: map[string]any{"cost_center": "   "}},
			{name: "over 64 bytes", body: map[string]any{"cost_center": strings.Repeat("C", 65)}},
		}
		for _, tc := range cases {
			status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", tc.body)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("%s status = %d, want 422", tc.name, status)
			}
		}
		if events := streamEventCount(t, "expense", expenseID); events != 1 {
			t.Fatalf("expense event count after invalid approvals = %d, want 1", events)
		}
		if count := scalarInt(t, `SELECT count(*) FROM reimbursement.events`); count != 0 {
			t.Fatalf("reimbursement events after invalid approvals = %d, want 0", count)
		}

		validCostCenter := strings.Repeat("C", 64)
		status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", map[string]any{
			"cost_center": validCostCenter,
		})
		if status != http.StatusOK {
			t.Fatalf("64-byte cost_center approve status = %d, want 200", status)
		}
		reimbursement := app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")
		if reimbursement.CostCenter != validCostCenter {
			t.Fatalf("reimbursement cost_center = %q, want %q", reimbursement.CostCenter, validCostCenter)
		}
		expense := app.waitForExpense(expenseID, employeeID, "Employee", "approved")
		if expense.CostCenter != validCostCenter {
			t.Fatalf("expense cost_center = %q, want %q", expense.CostCenter, validCostCenter)
		}
	})

	t.Run("reimbursement causation and trace match originating expense approved event", func(t *testing.T) {
		app := newTestApp(t, false, nil)
		employeeID := newUUID(t)
		approverID := newUUID(t)
		expenseID := newUUID(t)
		ctx := context.Background()

		status, _ := app.do(ctx, http.MethodPost, "/v1/expenses", employeeID, "Employee", map[string]any{
			"expense_id":  expenseID,
			"currency":    "USD",
			"total_cents": 900,
			"description": "Causation propagation",
		})
		if status != http.StatusOK {
			t.Fatalf("submit status = %d, want 200", status)
		}
		status, _ = app.do(ctx, http.MethodPost, "/v1/expenses/"+expenseID+"/approve", approverID, "FinanceApprover", map[string]any{
			"cost_center": "CC-ENG-100",
		})
		if status != http.StatusOK {
			t.Fatalf("approve status = %d, want 200", status)
		}
		app.waitForReimbursement(expenseID, employeeID, "Employee", "succeeded")

		dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var approvedEventID, approvedTraceID string
		if err := fixturePool.QueryRow(dbCtx, `
			SELECT event_id::text, COALESCE(trace_id, '')
			FROM expense.events
			WHERE stream_type = 'expense' AND stream_id = $1 AND event_type = 'ExpenseApproved'
			ORDER BY stream_version DESC
			LIMIT 1
		`, expenseID).Scan(&approvedEventID, &approvedTraceID); err != nil {
			t.Fatalf("query ExpenseApproved event: %v", err)
		}
		if approvedTraceID == "" {
			t.Fatal("ExpenseApproved event has empty trace_id")
		}

		var requestedCausationID, requestedTraceID string
		if err := fixturePool.QueryRow(dbCtx, `
			SELECT COALESCE(causation_id, ''), COALESCE(trace_id, '')
			FROM reimbursement.events
			WHERE stream_type = 'reimbursement' AND stream_id = $1 AND event_type = 'PayoutRequested'
			ORDER BY stream_version ASC
			LIMIT 1
		`, expenseID).Scan(&requestedCausationID, &requestedTraceID); err != nil {
			t.Fatalf("query PayoutRequested event: %v", err)
		}
		if requestedCausationID != approvedEventID {
			t.Fatalf("PayoutRequested causation_id = %q, want %q", requestedCausationID, approvedEventID)
		}
		if requestedTraceID != approvedTraceID {
			t.Fatalf("PayoutRequested trace_id = %q, want %q", requestedTraceID, approvedTraceID)
		}

		rows, err := fixturePool.Query(dbCtx, `
			SELECT COALESCE(trace_id, '')
			FROM reimbursement.events
			WHERE stream_type = 'reimbursement' AND stream_id = $1
		`, expenseID)
		if err != nil {
			t.Fatalf("query reimbursement trace ids: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var traceID string
			if scanErr := rows.Scan(&traceID); scanErr != nil {
				t.Fatalf("scan reimbursement trace id: %v", scanErr)
			}
			if traceID != approvedTraceID {
				t.Fatalf("reimbursement trace_id = %q, want %q", traceID, approvedTraceID)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("iterate reimbursement trace ids: %v", err)
		}
	})
}
