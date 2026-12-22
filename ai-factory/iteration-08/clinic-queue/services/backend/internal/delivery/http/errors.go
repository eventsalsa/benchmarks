package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"github.com/ogen-go/ogen/ogenerrors"

	consultationpublic "clinic-queue/backend/internal/component/consultation/public"
	receptionpublic "clinic-queue/backend/internal/component/reception/public"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

type httpStatusError struct {
	status  int
	code    string
	message string
}

func (e *httpStatusError) Error() string {
	return e.message
}

func newStatusError(status int, code, message string) error {
	return &httpStatusError{status: status, code: code, message: message}
}

func mapDomainError(err error) error {
	switch {
	case errors.Is(err, receptionpublic.ErrPatientNotFound),
		errors.Is(err, receptionpublic.ErrQueueEntryNotFound),
		errors.Is(err, receptionpublic.ErrKioskTokenNotFound),
		errors.Is(err, consultationpublic.ErrConsultationNotFound),
		errors.Is(err, consultationpublic.ErrPatientNotFound),
		errors.Is(err, consultationpublic.ErrFollowUpNotFound):
		return newStatusError(http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, receptionpublic.ErrPatientErased),
		errors.Is(err, consultationpublic.ErrPatientErased):
		return newStatusError(http.StatusGone, "gone", err.Error())
	case errors.Is(err, receptionpublic.ErrQueueEntryNotActive),
		errors.Is(err, receptionpublic.ErrQueueEntryPatientMismatch),
		errors.Is(err, receptionpublic.ErrKioskTokenNotActive),
		errors.Is(err, consultationpublic.ErrConsultationCompleted),
		errors.Is(err, consultationpublic.ErrConsultationPatientMismatch):
		return newStatusError(http.StatusConflict, "conflict", err.Error())
	case command.IsRejected(err):
		return newStatusError(http.StatusConflict, "conflict", err.Error())
	default:
		return newStatusError(http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

// ErrorHandler writes JSON ErrorResponse bodies and maps security and validation failures.
func ErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "internal server error"

	var statusErr *httpStatusError
	var securityErr *ogenerrors.SecurityError
	var decodeRequestErr *ogenerrors.DecodeRequestError
	var decodeParamsErr *ogenerrors.DecodeParamsError

	switch {
	case errors.As(err, &statusErr):
		status = statusErr.status
		code = statusErr.code
		message = statusErr.message
	case errors.As(err, &securityErr):
		var inner *httpStatusError
		if errors.As(securityErr.Err, &inner) {
			status = inner.status
			code = inner.code
			message = inner.message
		} else {
			status = http.StatusUnauthorized
			code = "unauthorized"
			message = "missing or invalid bearer token"
		}
	case errors.As(err, &decodeRequestErr), errors.As(err, &decodeParamsErr):
		status = http.StatusBadRequest
		code = "validation_error"
		message = err.Error()
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ogenapi.ErrorResponse{Code: code, Message: message})
}
