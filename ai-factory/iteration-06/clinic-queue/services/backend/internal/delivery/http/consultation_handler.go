package http

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	consultationcommands "clinicqueue/internal/component/consultation/public/commands"
	consultationqueries "clinicqueue/internal/component/consultation/public/queries"
)

// ConsultationHandler exposes consultation command and query HTTP endpoints.
type ConsultationHandler struct {
	commands *command.Bus
	queries  *query.Bus
}

// NewConsultationHandler constructs the consultation HTTP resource handler.
func NewConsultationHandler(
	commands *command.Bus,
	queries *query.Bus,
) *ConsultationHandler {
	if commands == nil || queries == nil {
		panic("delivery http: command and query buses are required")
	}
	return &ConsultationHandler{commands: commands, queries: queries}
}

// RecordClinicalNotes handles POST /v1/consultations/{consultation_id}/notes.
func (h *ConsultationHandler) RecordClinicalNotes(w http.ResponseWriter, r *http.Request) {
	cmd := &consultationcommands.RecordClinicalNotes{}
	if !decodeProtoBody(w, r, cmd) {
		return
	}
	cmd.ConsultationId = r.PathValue("consultation_id")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetConsultation handles GET /v1/consultations/{consultation_id}.
func (h *ConsultationHandler) GetConsultation(w http.ResponseWriter, r *http.Request) {
	q := &consultationqueries.GetConsultation{ConsultationId: r.PathValue("consultation_id")}
	resp, err := query.Execute[*consultationqueries.GetConsultationResponse](r.Context(), h.queries, q)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}
