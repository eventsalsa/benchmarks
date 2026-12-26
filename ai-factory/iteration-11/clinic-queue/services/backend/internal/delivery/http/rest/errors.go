package rest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	consultpub "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	receptionpub "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

// ErrorHandler maps ogen decode/security errors to uniform non-disclosing JSON responses.
func ErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusBadRequest
	msg := "invalid request"

	var secErr *ogenerrors.SecurityError
	switch {
	case errors.As(err, &secErr):
		if errors.Is(secErr.Err, ErrForbidden) {
			status = http.StatusForbidden
			msg = "forbidden"
		} else {
			status = http.StatusUnauthorized
			msg = "unauthorized"
		}
	case errors.Is(err, ErrForbidden):
		status = http.StatusForbidden
		msg = "forbidden"
	case errors.Is(err, ErrUnauthorized):
		status = http.StatusUnauthorized
		msg = "unauthorized"
	case errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
		status = http.StatusUnauthorized
		msg = "unauthorized"
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(gen.ErrorResponse{Error: msg})
}

func mapDomainError(err error) *gen.ErrorResponseStatusCode {
	switch {
	case errors.Is(err, receptionpub.ErrInvalidInput), errors.Is(err, consultpub.ErrInvalidInput):
		return errRes(http.StatusBadRequest, "invalid input")
	case errors.Is(err, receptionpub.ErrEmailAlreadyExists):
		return errRes(http.StatusConflict, "email already registered")
	case errors.Is(err, receptionpub.ErrPatientNotFound),
		errors.Is(err, receptionpub.ErrQueueEntryNotFound),
		errors.Is(err, receptionpub.ErrCredentialNotFound),
		errors.Is(err, consultpub.ErrConsultationNotFound):
		return errRes(http.StatusNotFound, "resource not found")
	case errors.Is(err, receptionpub.ErrPatientErased), errors.Is(err, consultpub.ErrPatientErased):
		return errRes(http.StatusGone, "patient data erased")
	case errors.Is(err, receptionpub.ErrCredentialInvalid):
		return errRes(http.StatusUnauthorized, "invalid or expired kiosk credential")
	case errors.Is(err, receptionpub.ErrActiveQueueEntry),
		errors.Is(err, receptionpub.ErrInvalidQueueState),
		errors.Is(err, consultpub.ErrInvalidConsultationState):
		return errRes(http.StatusConflict, "invalid state transition")
	default:
		return errRes(http.StatusInternalServerError, "internal error")
	}
}

func errRes(status int, msg string) *gen.ErrorResponseStatusCode {
	return &gen.ErrorResponseStatusCode{
		StatusCode: status,
		Response:   gen.ErrorResponse{Error: msg},
	}
}
