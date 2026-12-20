package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"

	consultationcommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/commands"
	consultationqueries "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/queries"
	triagecommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/commands"
	triagequeries "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/queries"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeErrorJSON(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := classifyHTTPStatus(err)
	if status == http.StatusInternalServerError {
		writeErrorJSON(w, status, "internal server error")
		return
	}
	writeErrorJSON(w, status, err.Error())
}

func classifyHTTPStatus(err error) int {
	switch {
	case errors.Is(err, triagecommands.ErrInvalidCheckIn),
		errors.Is(err, triagecommands.ErrInvalidTriage),
		errors.Is(err, triagecommands.ErrInvalidErasure),
		errors.Is(err, consultationcommands.ErrInvalidStart),
		errors.Is(err, consultationcommands.ErrInvalidHandover),
		errors.Is(err, consultationcommands.ErrInvalidCompletion):
		return http.StatusUnprocessableEntity
	case errors.Is(err, triagecommands.ErrTicketAlreadyExists),
		errors.Is(err, triagecommands.ErrAlreadyTriaged),
		errors.Is(err, triagecommands.ErrPatientContactErased),
		errors.Is(err, consultationcommands.ErrConsultationAlreadyCompleted):
		return http.StatusConflict
	case errors.Is(err, triagequeries.ErrTicketNotFound),
		errors.Is(err, triagecommands.ErrTicketNotCheckedIn),
		errors.Is(err, consultationcommands.ErrConsultationNotStarted),
		errors.Is(err, consultationqueries.ErrConsultationNotFound):
		return http.StatusNotFound
	case command.IsRejected(err):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}
