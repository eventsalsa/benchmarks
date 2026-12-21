package rest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eventsalsa.dev/cqrs/command"

	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	expensescommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/commands"
	payoutspublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
)

func TestRouterAuthMissingHeaders(t *testing.T) {
	router := NewRouter(nil, nil)
	cases := []struct {
		name    string
		method  string
		path    string
		role    string
		actorID string
	}{
		{"submit without headers", http.MethodPost, "/expenses", "", ""},
		{"approve missing actor id", http.MethodPost, "/expenses/exp-1/approve", RoleApprover, ""},
		{"reject missing role", http.MethodPost, "/expenses/exp-1/reject", "", "mgr-1"},
		{"retry missing headers", http.MethodPost, "/payouts/pay-1/retry", "", ""},
		{"get expense missing headers", http.MethodGet, "/expenses/exp-1", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
			if tc.role != "" {
				req.Header.Set(headerActorRole, tc.role)
			}
			if tc.actorID != "" {
				req.Header.Set(headerActorID, tc.actorID)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			var body errorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error == "" {
				t.Fatalf("error body = %q, unmarshal err = %v", rec.Body.String(), err)
			}
		})
	}
}

func TestRouterUnknownRoleAndForbiddenRoute(t *testing.T) {
	router := NewRouter(nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/expenses", strings.NewReader(`{}`))
	req.Header.Set(headerActorRole, "Admin")
	req.Header.Set(headerActorID, "admin-1")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unknown role status = %d, want 403", rec.Code)
	}
	var unknown errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &unknown); err != nil || !strings.Contains(unknown.Error, "unknown actor role") {
		t.Fatalf("unknown role body = %q, unmarshal err = %v", rec.Body.String(), err)
	}

	cases := []struct {
		name string
		role string
		path string
	}{
		{"approver cannot submit", RoleApprover, "/expenses"},
		{"approver cannot attach receipt", RoleApprover, "/expenses/exp-1/receipts"},
		{"employee cannot approve", RoleEmployee, "/expenses/exp-1/approve"},
		{"employee cannot reject", RoleEmployee, "/expenses/exp-1/reject"},
		{"employee cannot retry payout", RoleEmployee, "/payouts/pay-1/retry"},
		{"approver cannot retry payout", RoleApprover, "/payouts/pay-1/retry"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{}`))
			req.Header.Set(headerActorRole, tc.role)
			req.Header.Set(headerActorID, "actor-1")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
			var body errorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !strings.Contains(body.Error, "not permitted") {
				t.Fatalf("body = %q, unmarshal err = %v", rec.Body.String(), err)
			}
		})
	}
}

func TestMapError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"expense not found", expensespublic.ErrExpenseNotFound, http.StatusNotFound},
		{"payout not found", payoutspublic.ErrPayoutNotFound, http.StatusNotFound},
		{"self approval", expensespublic.ErrSelfApprovalForbidden, http.StatusForbidden},
		{"wrapped positive amount", fmt.Errorf("wrap: %w", expensespublic.ErrAmountMustBePositive), http.StatusBadRequest},
		{"unsupported currency", expensespublic.ErrUnsupportedCurrency, http.StatusBadRequest},
		{"invalid receipt", expensespublic.ErrInvalidReceiptID, http.StatusBadRequest},
		{"gateway ref required", payoutspublic.ErrGatewayRefRequired, http.StatusBadRequest},
		{"failure reason required", payoutspublic.ErrFailureReasonRequired, http.StatusBadRequest},
		{"already submitted", expensespublic.ErrExpenseAlreadySubmitted, http.StatusConflict},
		{"already approved", expensespublic.ErrExpenseAlreadyApproved, http.StatusConflict},
		{"payout already executed", payoutspublic.ErrPayoutAlreadyExecuted, http.StatusConflict},
		{"concurrency conflict", payoutspublic.ErrConcurrencyConflict, http.StatusConflict},
		{"unexpected error", errors.New("boom"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapError(tc.err); got != tc.want {
				t.Fatalf("mapError(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

func TestRouterMapsCommandRejection(t *testing.T) {
	bus, err := command.NewBus(command.WithMiddleware(command.ObservabilityMiddleware()))
	if err != nil {
		t.Fatalf("NewBus: %v", err)
	}
	if regErr := command.Register(bus, command.Func[*expensescommands.SubmitExpense](
		func(context.Context, *expensescommands.SubmitExpense) error {
			return command.Reject(expensespublic.ErrAmountMustBePositive)
		},
	)); regErr != nil {
		t.Fatalf("Register: %v", regErr)
	}
	router := NewRouter(bus, nil)
	req := httptest.NewRequest(http.MethodPost, "/expenses", strings.NewReader(
		`{"expense_id":"exp-1","employee_id":"emp-1","amount_cents":-1,"currency":"USD","description":"x"}`,
	))
	req.Header.Set(headerActorRole, RoleEmployee)
	req.Header.Set(headerActorID, "emp-1")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var body errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error != expensespublic.ErrAmountMustBePositive.Error() {
		t.Fatalf("body = %q, unmarshal err = %v", rec.Body.String(), err)
	}
}

func TestRouterSubmitExpenseActorBinding(t *testing.T) {
	bus, err := command.NewBus(command.WithMiddleware(command.ObservabilityMiddleware()))
	if err != nil {
		t.Fatalf("NewBus: %v", err)
	}
	var dispatched []*expensescommands.SubmitExpense
	if regErr := command.Register(bus, command.Func[*expensescommands.SubmitExpense](
		func(_ context.Context, cmd *expensescommands.SubmitExpense) error {
			dispatched = append(dispatched, cmd)
			return nil
		},
	)); regErr != nil {
		t.Fatalf("Register: %v", regErr)
	}
	router := NewRouter(bus, nil)
	post := func(employeeID string) (int, []byte) {
		body := `{"expense_id":"exp-1","amount_cents":100,"currency":"USD","description":"x"}`
		if employeeID != "" {
			body = `{"expense_id":"exp-1","employee_id":"` + employeeID + `","amount_cents":100,"currency":"USD","description":"x"}`
		}
		req := httptest.NewRequest(http.MethodPost, "/expenses", strings.NewReader(body))
		req.Header.Set(headerActorRole, RoleEmployee)
		req.Header.Set(headerActorID, "emp-1")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	if code, body := post("emp-2"); code != http.StatusForbidden ||
		!strings.Contains(string(body), "employee_id must match authenticated actor") || len(dispatched) != 0 {
		t.Fatalf("spoofed employee_id = %d/%q dispatched=%d, want 403 refusal with no dispatch",
			code, string(body), len(dispatched))
	}
	if code, body := post(""); code != http.StatusNoContent {
		t.Fatalf("empty employee_id status/body = %d/%q, want 204", code, string(body))
	}
	if len(dispatched) != 1 || dispatched[0].GetEmployeeId() != "emp-1" {
		t.Fatalf("dispatched employee_id = %v, want emp-1", dispatched)
	}
}
