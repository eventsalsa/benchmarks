package http

import (
	"encoding/json"
	"errors"
	"net/http"

	lendingpublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public"
)

var (
	errUnauthorized    = errors.New("unauthorized")
	errForbidden       = errors.New("forbidden")
	errInvalidJSON     = errors.New("invalid JSON body")
	errPayloadTooLarge = errors.New("request body too large")
)

func writeError(w http.ResponseWriter, err error) {
	status := statusForError(err)
	message := err.Error()
	if status == http.StatusInternalServerError {
		message = "internal server error"
	}
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, errUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, errForbidden):
		return http.StatusForbidden
	case errors.Is(err, errInvalidJSON):
		return http.StatusBadRequest
	case errors.Is(err, errPayloadTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, lendingpublic.ErrInvalidCopyMetadata),
		errors.Is(err, lendingpublic.ErrInvalidLoanRequest),
		errors.Is(err, lendingpublic.ErrInvalidReturnCondition),
		errors.Is(err, lendingpublic.ErrInvalidClearance):
		return http.StatusBadRequest
	case errors.Is(err, lendingpublic.ErrCopyNotFound):
		return http.StatusNotFound
	case errors.Is(err, lendingpublic.ErrCopyAlreadyCataloged),
		errors.Is(err, lendingpublic.ErrCopyNotAvailable),
		errors.Is(err, lendingpublic.ErrLoanNotActive),
		errors.Is(err, lendingpublic.ErrCopyNotPendingDisposition),
		errors.Is(err, lendingpublic.ErrCopyNotQuarantined),
		errors.Is(err, lendingpublic.ErrConcurrencyConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
