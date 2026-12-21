package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"

	consultationpublic "clinicqueue/internal/component/consultation/public"
	receptionpublic "clinicqueue/internal/component/reception/public"
)

type errorBody struct {
	Error string `json:"error"`
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorBody{Error: message})
}

func writeDomainError(w http.ResponseWriter, err error) {
	status, known := mapErrorStatus(err)
	if !known {
		if command.IsRejected(err) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSONError(w, status, err.Error())
}

func mapErrorStatus(err error) (int, bool) {
	switch {
	case errors.Is(err, receptionpublic.ErrMissingPatientDetails),
		errors.Is(err, receptionpublic.ErrInvalidCheckIn),
		errors.Is(err, receptionpublic.ErrInvalidRoom),
		errors.Is(err, receptionpublic.ErrInvalidClinicID),
		errors.Is(err, receptionpublic.ErrInvalidKioskToken),
		errors.Is(err, consultationpublic.ErrMissingClinicalNotes):
		return http.StatusBadRequest, true
	case errors.Is(err, receptionpublic.ErrPatientNotFound),
		errors.Is(err, receptionpublic.ErrUnknownPatient),
		errors.Is(err, receptionpublic.ErrKioskSessionNotFound),
		errors.Is(err, consultationpublic.ErrConsultationNotFound):
		return http.StatusNotFound, true
	case errors.Is(err, receptionpublic.ErrPatientAlreadyRegistered),
		errors.Is(err, receptionpublic.ErrDuplicatePatientContact),
		errors.Is(err, receptionpublic.ErrQueueEmpty):
		return http.StatusConflict, true
	case errors.Is(err, receptionpublic.ErrPatientKeyDestroyed),
		errors.Is(err, receptionpublic.ErrPatientErased),
		errors.Is(err, consultationpublic.ErrPatientKeyDestroyed):
		return http.StatusGone, true
	default:
		return 0, false
	}
}
