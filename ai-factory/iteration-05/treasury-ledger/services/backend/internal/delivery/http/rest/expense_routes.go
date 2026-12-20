package rest

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/query"

	expensecommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/commands"
	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
)

const maxRequestBodyBytes = 1 << 20

type submitExpenseRequest struct {
	ExpenseID   string `json:"expense_id"`
	Currency    string `json:"currency"`
	TotalCents  int64  `json:"total_cents"`
	Description string `json:"description"`
}

type addReceiptLineRequest struct {
	LineID      string `json:"line_id"`
	Merchant    string `json:"merchant"`
	AmountCents int64  `json:"amount_cents"`
}

type approveExpenseRequest struct {
	CostCenter string `json:"cost_center"`
}

type rejectExpenseRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) registerExpenseRoutes() {
	s.mux.HandleFunc("POST /v1/expenses", s.handleSubmitExpense)
	s.mux.HandleFunc("POST /v1/expenses/{id}/lines", s.handleAddReceiptLine)
	s.mux.HandleFunc("POST /v1/expenses/{id}/approve", s.handleApproveExpense)
	s.mux.HandleFunc("POST /v1/expenses/{id}/reject", s.handleRejectExpense)
	s.mux.HandleFunc("GET /v1/expenses/{id}", s.handleGetExpense)
}

func (s *Server) handleSubmitExpense(w http.ResponseWriter, r *http.Request) {
	actor, err := authorize(r, RoleEmployee)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	var req submitExpenseRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	expenseID := strings.TrimSpace(req.ExpenseID)
	if expenseID == "" {
		expenseID = uuid.NewString()
	}
	cmd := expensecommands.SubmitExpenseV1{
		ExpenseID:   expenseID,
		EmployeeID:  actor.ID,
		Currency:    req.Currency,
		TotalCents:  req.TotalCents,
		Description: req.Description,
	}
	if err := s.commandBus.Dispatch(WithActor(r.Context(), actor), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"expense_id": expenseID})
}

func (s *Server) handleAddReceiptLine(w http.ResponseWriter, r *http.Request) {
	actor, err := authorize(r, RoleEmployee)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	expenseID := strings.TrimSpace(r.PathValue("id"))
	var req addReceiptLineRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	lineID := strings.TrimSpace(req.LineID)
	if lineID == "" {
		lineID = uuid.NewString()
	}
	cmd := expensecommands.AddReceiptLineV1{
		ExpenseID:   expenseID,
		EmployeeID:  actor.ID,
		LineID:      lineID,
		Merchant:    req.Merchant,
		AmountCents: req.AmountCents,
	}
	if err := s.commandBus.Dispatch(WithActor(r.Context(), actor), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"expense_id": expenseID, "line_id": lineID})
}

func (s *Server) handleApproveExpense(w http.ResponseWriter, r *http.Request) {
	actor, err := authorize(r, RoleFinanceApprover)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	expenseID := strings.TrimSpace(r.PathValue("id"))
	var req approveExpenseRequest
	if !decodeOptionalJSONBody(w, r, &req) {
		return
	}
	cmd := expensecommands.ApproveExpenseV1{
		ExpenseID:  expenseID,
		ApproverID: actor.ID,
		CostCenter: req.CostCenter,
	}
	if err := s.commandBus.Dispatch(WithActor(r.Context(), actor), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"expense_id": expenseID})
}

func (s *Server) handleRejectExpense(w http.ResponseWriter, r *http.Request) {
	actor, err := authorize(r, RoleFinanceApprover)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	expenseID := strings.TrimSpace(r.PathValue("id"))
	var req rejectExpenseRequest
	if !decodeOptionalJSONBody(w, r, &req) {
		return
	}
	cmd := expensecommands.RejectExpenseV1{
		ExpenseID:  expenseID,
		ApproverID: actor.ID,
		Reason:     req.Reason,
	}
	if err := s.commandBus.Dispatch(WithActor(r.Context(), actor), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"expense_id": expenseID})
}

func (s *Server) handleGetExpense(w http.ResponseWriter, r *http.Request) {
	actor, err := authorize(r, RoleEmployee, RoleFinanceApprover)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	expenseID := strings.TrimSpace(r.PathValue("id"))
	summary, err := query.Execute[expensequeries.ExpenseSummaryV1, expensequeries.GetExpenseV1](
		WithActor(r.Context(), actor),
		s.queryBus,
		expensequeries.GetExpenseV1{ExpenseID: expenseID},
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		writeBadRequest(w, "request body is required")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err := decoder.Decode(dst); err != nil {
		writeBadRequest(w, "invalid JSON request body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeBadRequest(w, "invalid JSON request body")
		return false
	}
	return true
}

func decodeOptionalJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		writeBadRequest(w, "invalid JSON request body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeBadRequest(w, "invalid JSON request body")
		return false
	}
	return true
}
