package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	persist "eventsalsa.dev/cqrs/persistence"

	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
)

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// mapError translates public contract sentinels and command rejections into
// deterministic HTTP status codes.
func mapError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "internal server error"
	switch {
	case errors.Is(err, public.ErrInvalidCopyID),
		errors.Is(err, public.ErrInvalidISBN),
		errors.Is(err, public.ErrBlankTitle),
		errors.Is(err, public.ErrInvalidLoanID),
		errors.Is(err, public.ErrInvalidPatronID),
		errors.Is(err, public.ErrInvalidReservationID),
		errors.Is(err, public.ErrInvalidLoanDuration),
		errors.Is(err, public.ErrInvalidLateDays),
		errors.Is(err, public.ErrInvalidFeeAmount),
		errors.Is(err, public.ErrInvalidTimestamp):
		status = http.StatusBadRequest
		message = err.Error()
	case errors.Is(err, public.ErrCopyNotFound),
		errors.Is(err, public.ErrReservationNotFound):
		status = http.StatusNotFound
		message = err.Error()
	case errors.Is(err, public.ErrCopyMetadataConflict),
		errors.Is(err, public.ErrCopyAlreadyCheckedOut),
		errors.Is(err, public.ErrCopyNotCheckedOut),
		errors.Is(err, public.ErrWrongBorrowerOrLoan),
		errors.Is(err, public.ErrCopyReservedForAnotherPatron),
		errors.Is(err, public.ErrPatronAlreadyReserved),
		errors.Is(err, public.ErrReservationConflict),
		errors.Is(err, public.ErrWrongReservationPatron),
		errors.Is(err, public.ErrReservationAlreadyClaimed),
		errors.Is(err, public.ErrReservationNotReady):
		status = http.StatusConflict
		message = err.Error()
	case errors.Is(err, persist.ErrConcurrencyConflict):
		status = http.StatusConflict
		message = err.Error()
	case command.IsRejected(err):
		status = http.StatusConflict
		message = err.Error()
	}
	writeError(w, status, message)
}
