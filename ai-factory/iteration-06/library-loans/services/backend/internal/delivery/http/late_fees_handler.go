package httpdelivery

import (
	"net/http"

	"eventsalsa.dev/cqrs/query"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

type LateFeesHandler struct {
	queries *query.Bus
}

func NewLateFeesHandler(queryBus *query.Bus) *LateFeesHandler {
	return &LateFeesHandler{queries: queryBus}
}

func (h *LateFeesHandler) ListLateFees(w http.ResponseWriter, r *http.Request) {
	list, err := query.Execute[*queries.LateFeeList](
		r.Context(),
		h.queries,
		queries.ListLateFees{},
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, list)
}

func (h *LateFeesHandler) GetLateFee(w http.ResponseWriter, r *http.Request) {
	view, err := query.Execute[*queries.LateFeeView](
		r.Context(),
		h.queries,
		queries.GetLateFee{LoanID: r.PathValue("loanID")},
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, view)
}
