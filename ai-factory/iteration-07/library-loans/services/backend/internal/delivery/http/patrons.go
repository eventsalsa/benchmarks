package http

import (
	"net/http"

	"google.golang.org/protobuf/encoding/protojson"

	"eventsalsa.dev/cqrs/query"

	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

func (h *Handler) getPatronLateFees(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	patronID := r.PathValue("patronID")
	if principal.Role != RoleLibrarian {
		if principal.Role != RolePatron || principal.Subject != patronID {
			writeError(w, http.StatusForbidden, "librarian or matching patron role required")
			return
		}
	}
	summary, err := query.Execute[*queriesv1.PatronLateFeeSummary](r.Context(), h.queryBus, queriesv1.GetPatronLateFees{
		PatronID: patronID,
	})
	if err != nil {
		mapError(w, err)
		return
	}
	payload, err := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}.Marshal(summary)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}
