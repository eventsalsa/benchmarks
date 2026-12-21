package rest

import (
	"net/http"

	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/commands"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/queries"
)

func (s *Server) handleSubmitExpense(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireRole(w, r, RoleEmployee)
	if !ok {
		return
	}
	cmd := &commands.SubmitExpense{}
	if err := decodeProto(r, cmd, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cmd.GetEmployeeId() != "" && cmd.GetEmployeeId() != actor.ID {
		writeError(w, http.StatusForbidden, "employee_id must match authenticated actor")
		return
	}
	cmd.EmployeeId = actor.ID
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeMappedError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAttachReceipt(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireRole(w, r, RoleEmployee)
	if !ok {
		return
	}
	cmd := &commands.AttachReceipt{}
	if err := decodeProto(r, cmd, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cmd.ExpenseId = r.PathValue("expense_id")
	cmd.EmployeeId = actor.ID
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeMappedError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleApproveExpense(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireRole(w, r, RoleApprover)
	if !ok {
		return
	}
	cmd := &commands.ApproveExpense{}
	if err := decodeProto(r, cmd, true); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cmd.ExpenseId = r.PathValue("expense_id")
	cmd.ApproverId = actor.ID
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeMappedError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRejectExpense(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireRole(w, r, RoleApprover)
	if !ok {
		return
	}
	cmd := &commands.RejectExpense{}
	if err := decodeProto(r, cmd, true); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cmd.ExpenseId = r.PathValue("expense_id")
	cmd.ApproverId = actor.ID
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeMappedError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetExpense(w http.ResponseWriter, r *http.Request) {
	summary, err := query.Execute[*queries.ExpenseSummary](r.Context(), s.queries, &queries.GetExpense{
		ExpenseId: r.PathValue("expense_id"),
	})
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeProtoJSON(w, summary)
}
