package rest

import (
	"net/http"
	"strings"

	"eventsalsa.dev/cqrs/query"

	reimbursementqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/public/queries"
)

func (s *Server) registerReimbursementRoutes() {
	s.mux.HandleFunc("GET /v1/reimbursements/{id}", s.handleGetReimbursement)
}

func (s *Server) handleGetReimbursement(w http.ResponseWriter, r *http.Request) {
	actor, err := authorize(r, RoleEmployee, RoleFinanceApprover)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	reimbursementID := strings.TrimSpace(r.PathValue("id"))
	summary, err := query.Execute[reimbursementqueries.ReimbursementSummaryV1, reimbursementqueries.GetReimbursementV1](
		WithActor(r.Context(), actor),
		s.queryBus,
		reimbursementqueries.GetReimbursementV1{ReimbursementID: reimbursementID},
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
