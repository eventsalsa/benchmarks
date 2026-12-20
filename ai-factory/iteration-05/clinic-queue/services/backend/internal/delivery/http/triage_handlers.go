package http

import (
	"net/http"
	"strings"

	"eventsalsa.dev/cqrs/query"

	triagecommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/commands"
	triagequeries "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/queries"
)

func (s *Server) checkInPatient(w http.ResponseWriter, r *http.Request) {
	var cmd triagecommands.CheckInPatient
	if err := decodeJSONBody(r, &cmd); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"ticket_id": strings.TrimSpace(cmd.TicketID),
	})
}

func (s *Server) assessTriage(w http.ResponseWriter, r *http.Request) {
	var cmd triagecommands.AssessTriage
	if err := decodeJSONBody(r, &cmd); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	cmd.TicketID = r.PathValue("ticket_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"ticket_id": cmd.TicketID,
		"status":    "triaged",
	})
}

func (s *Server) erasePatientContact(w http.ResponseWriter, r *http.Request) {
	var cmd triagecommands.ErasePatientContact
	if err := decodeJSONBody(r, &cmd); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	cmd.TicketID = r.PathValue("ticket_id")
	if err := s.commandBus.Dispatch(r.Context(), cmd); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticket_id":      cmd.TicketID,
		"contact_erased": true,
	})
}

func (s *Server) getTriageTicket(w http.ResponseWriter, r *http.Request) {
	view, err := query.Execute[triagequeries.TriageTicketView](r.Context(), s.queryBus, triagequeries.GetTriageTicket{
		TicketID: r.PathValue("ticket_id"),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) listTriageQueue(w http.ResponseWriter, r *http.Request) {
	items, err := query.Execute[[]triagequeries.TriageQueueItem](r.Context(), s.queryBus, triagequeries.ListTriageQueue{})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}
