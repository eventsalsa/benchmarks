package httpdelivery

import (
	"encoding/json"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"

	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
)

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, public.ErrInvalidCopyDetails),
		errors.Is(err, public.ErrInvalidCheckout),
		errors.Is(err, public.ErrInvalidLoanID),
		errors.Is(err, public.ErrInvalidReturn),
		errors.Is(err, public.ErrInvalidReservation),
		errors.Is(err, public.ErrInvalidReservationID):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, public.ErrInvalidLoanDuration):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, public.ErrCopyNotFound),
		errors.Is(err, public.ErrLateFeeNotFound),
		errors.Is(err, public.ErrReservationNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, public.ErrReservationNotOwned):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, public.ErrCopyAlreadyRegistered),
		errors.Is(err, public.ErrCopyAlreadyCheckedOut),
		errors.Is(err, public.ErrLoanNotActive),
		errors.Is(err, public.ErrCopyReservedByOther),
		errors.Is(err, public.ErrPatronAlreadyHoldsLoan),
		errors.Is(err, public.ErrConcurrencyConflict):
		writeError(w, http.StatusConflict, err.Error())
	case command.IsRejected(err):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
