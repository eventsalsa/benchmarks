package rest

import (
	"encoding/json"
	"errors"
	"net/http"

	consultationpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
	receptionpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func writeReceptionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, receptionpublic.ErrInvalidRequest),
		errors.Is(err, receptionpublic.ErrPatientValidation),
		errors.Is(err, receptionpublic.ErrQueueEntryValidation),
		errors.Is(err, receptionpublic.ErrKioskTokenValidation):
		writeError(w, http.StatusBadRequest, "invalid_request")
	case errors.Is(err, receptionpublic.ErrPatientNotFound),
		errors.Is(err, receptionpublic.ErrQueueEntryNotFound),
		errors.Is(err, receptionpublic.ErrKioskTokenNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, receptionpublic.ErrPatientAlreadyRegistered),
		errors.Is(err, receptionpublic.ErrPhoneAlreadyInUse),
		errors.Is(err, receptionpublic.ErrQueueEntryConflict),
		errors.Is(err, receptionpublic.ErrKioskTokenExists),
		errors.Is(err, receptionpublic.ErrConcurrencyConflict):
		writeError(w, http.StatusConflict, "conflict")
	case errors.Is(err, receptionpublic.ErrPatientErased):
		writeError(w, http.StatusGone, "patient_erased")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error")
	}
}

func writeConsultationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, consultationpublic.ErrInvalidRequest):
		writeError(w, http.StatusBadRequest, "invalid_request")
	case errors.Is(err, consultationpublic.ErrConsultationNotFound),
		errors.Is(err, consultationpublic.ErrPatientNotFound),
		errors.Is(err, consultationpublic.ErrFollowUpNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, consultationpublic.ErrConsultationConflict),
		errors.Is(err, consultationpublic.ErrFollowUpConflict),
		errors.Is(err, consultationpublic.ErrConcurrencyConflict):
		writeError(w, http.StatusConflict, "conflict")
	case errors.Is(err, consultationpublic.ErrPatientErased):
		writeError(w, http.StatusGone, "patient_erased")
	case errors.Is(err, consultationpublic.ErrConsultationRedacted):
		writeError(w, http.StatusGone, "consultation_redacted")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error")
	}
}
