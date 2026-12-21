package rest

import (
	"net/http"

	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/queries"
)

func (s *Server) handleRetryPayout(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireRole(w, r, RoleFinanceOperator); !ok {
		return
	}
	cmd := &commands.RetryPayout{PayoutId: r.PathValue("payout_id")}
	if err := s.commands.Dispatch(r.Context(), cmd); err != nil {
		writeMappedError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetPayout(w http.ResponseWriter, r *http.Request) {
	entry, err := query.Execute[*queries.PayoutLedgerEntry](r.Context(), s.queries, &queries.GetPayout{
		PayoutId: r.PathValue("payout_id"),
	})
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeProtoJSON(w, entry)
}
