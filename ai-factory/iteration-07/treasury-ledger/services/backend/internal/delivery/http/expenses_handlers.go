package deliveryhttp

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/commands"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/queries"
)

// ExpensesHandlers serves the expenses REST endpoints.
type ExpensesHandlers struct {
	commands *command.Bus
	queries  *query.Bus
}

// NewExpensesHandlers constructs Expense HTTP handlers.
func NewExpensesHandlers(commands *command.Bus, queries *query.Bus) *ExpensesHandlers {
	return &ExpensesHandlers{commands: commands, queries: queries}
}

// Submit handles POST /expenses.
func (h *ExpensesHandlers) Submit(w http.ResponseWriter, r *http.Request) {
	actor, ctx, ok := authenticate(w, r)
	if !ok {
		return
	}
	if !requireRole(w, actor, RoleEmployee) {
		return
	}

	var cmd commands.SubmitExpense
	if !decodeJSON(w, r, &cmd) {
		return
	}
	cmd.SubmitterID = actor.ID
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"expense_id": cmd.ExpenseID, "status": "submitted"})
}

// AttachReceipt handles POST /expenses/{id}/receipts.
func (h *ExpensesHandlers) AttachReceipt(w http.ResponseWriter, r *http.Request) {
	actor, ctx, ok := authenticate(w, r)
	if !ok {
		return
	}
	if !requireRole(w, actor, RoleEmployee) {
		return
	}

	var cmd commands.AttachReceipt
	if !decodeJSON(w, r, &cmd) {
		return
	}
	cmd.ExpenseID = r.PathValue("id")
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"expense_id": cmd.ExpenseID, "status": "receipt_attached"})
}

// Approve handles POST /expenses/{id}/approve.
func (h *ExpensesHandlers) Approve(w http.ResponseWriter, r *http.Request) {
	actor, ctx, ok := authenticate(w, r)
	if !ok {
		return
	}
	if !requireRole(w, actor, RoleManager) {
		return
	}

	var body struct {
		CostCenter string `json:"cost_center"`
	}
	if !decodeOptionalJSON(w, r, &body) {
		return
	}
	cmd := commands.ApproveExpense{
		ExpenseID:  r.PathValue("id"),
		ApproverID: actor.ID,
		CostCenter: body.CostCenter,
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"expense_id": cmd.ExpenseID, "status": "approved"})
}

// Reject handles POST /expenses/{id}/reject.
func (h *ExpensesHandlers) Reject(w http.ResponseWriter, r *http.Request) {
	actor, ctx, ok := authenticate(w, r)
	if !ok {
		return
	}
	if !requireRole(w, actor, RoleManager) {
		return
	}

	var cmd commands.RejectExpense
	if !decodeJSON(w, r, &cmd) {
		return
	}
	cmd.ExpenseID = r.PathValue("id")
	cmd.ApproverID = actor.ID
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"expense_id": cmd.ExpenseID, "status": "rejected"})
}

// List handles GET /expenses.
func (h *ExpensesHandlers) List(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := authenticate(w, r); !ok {
		return
	}
	summaries, err := query.Execute[[]queries.ExpenseSummary](r.Context(), h.queries, queries.ListExpenseSummaries{})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summaries)
}

// Get handles GET /expenses/{id}.
func (h *ExpensesHandlers) Get(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := authenticate(w, r); !ok {
		return
	}
	summary, err := query.Execute[queries.ExpenseSummary](r.Context(), h.queries, queries.GetExpenseSummary{
		ExpenseID: r.PathValue("id"),
	})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
