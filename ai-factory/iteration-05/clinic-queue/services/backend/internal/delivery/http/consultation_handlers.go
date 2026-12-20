package http

import (
	"net/http"
	"strings"

	"eventsalsa.dev/cqrs/query"

	consultationcommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/commands"
	consultationqueries "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/queries"
)

func (s *Server) handOverConsultation(w http.ResponseWriter, r *http.Request) {
	var cmd consultationcommands.HandOverConsultation
	if err := decodeJSONBody(r, &cmd); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	cmd.ConsultationID = r.PathValue("consultation_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"consultation_id":       cmd.ConsultationID,
		"assigned_physician_id": strings.TrimSpace(cmd.ToPhysicianID),
	})
}

func (s *Server) completeConsultation(w http.ResponseWriter, r *http.Request) {
	var cmd consultationcommands.CompleteConsultation
	if err := decodeJSONBody(r, &cmd); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	cmd.ConsultationID = r.PathValue("consultation_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"consultation_id": cmd.ConsultationID,
		"status":          "completed",
	})
}

func (s *Server) getConsultation(w http.ResponseWriter, r *http.Request) {
	view, err := query.Execute[consultationqueries.ConsultationView](r.Context(), s.queryBus, consultationqueries.GetConsultation{
		ConsultationID: r.PathValue("consultation_id"),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
