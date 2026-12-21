//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

type httpResult struct {
	status int
	body   []byte
	err    error
}

func runConcurrent(t *testing.T, count int, fn func(i int) (int, []byte, error)) []httpResult {
	t.Helper()
	start := make(chan struct{})
	results := make(chan httpResult, count)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			status, body, err := fn(idx)
			results <- httpResult{status: status, body: body, err: err}
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	out := make([]httpResult, 0, count)
	for result := range results {
		out = append(out, result)
	}
	return out
}

func requireOneSuccessOneConflict(t *testing.T, label string, results []httpResult) {
	t.Helper()
	successes, conflicts := 0, 0
	for _, result := range results {
		if result.err != nil {
			t.Fatalf("%s request error: %v", label, result.err)
		}
		switch result.status {
		case http.StatusNoContent:
			successes++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("%s unexpected status = %d (body: %s)", label, result.status, string(result.body))
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("%s successes=%d conflicts=%d, want 1 and 1", label, successes, conflicts)
	}
}

func TestProbeConcurrentOptimisticConcurrencyConflict(t *testing.T) {
	resetDB(t)
	app := startUntracedApp(t, false, "", nil)
	client := newAPIClient(startHTTPServer(t, app, ""))
	expenseID := "exp-occ-1"

	submitResults := runConcurrent(t, 2, func(i int) (int, []byte, error) {
		return client.doRaw(http.MethodPost, "/expenses", rest.RoleEmployee, "emp-1", map[string]any{
			"expense_id":   expenseID,
			"employee_id":  "emp-1",
			"amount_cents": 5000,
			"currency":     "USD",
			"description":  fmt.Sprintf("variant-%d", i),
		})
	})
	requireOneSuccessOneConflict(t, "concurrent submit", submitResults)
	if events := queryCount(t,
		`SELECT count(*) FROM expenses.events WHERE stream_id = $1 AND event_type = 'ExpenseSubmitted'`,
		expenseID,
	); events != 1 {
		t.Fatalf("ExpenseSubmitted events = %d, want 1", events)
	}

	approvers := []string{"mgr-1", "mgr-2"}
	approveResults := runConcurrent(t, 2, func(i int) (int, []byte, error) {
		return client.doRaw(http.MethodPost, "/expenses/"+expenseID+"/approve",
			rest.RoleApprover, approvers[i], map[string]any{})
	})
	requireOneSuccessOneConflict(t, "concurrent approve", approveResults)
	if events := queryCount(t,
		`SELECT count(*) FROM expenses.events WHERE stream_id = $1 AND event_type = 'ExpenseApproved'`,
		expenseID,
	); events != 1 {
		t.Fatalf("ExpenseApproved events = %d, want 1", events)
	}
}
