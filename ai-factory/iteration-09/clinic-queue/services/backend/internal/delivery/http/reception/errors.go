package reception

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	publicerrors "clinicqueue.dev/backend/internal/component/reception/public/errors"
	ogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

func mapError(err error) *ogen.ErrorResponseStatusCode {
	status, code := 0, ""
	switch {
	case errors.Is(err, publicerrors.ErrInvalidPatientProfile),
		errors.Is(err, publicerrors.ErrInvalidEraseTimestamp),
		errors.Is(err, publicerrors.ErrInvalidQueueEntry),
		errors.Is(err, publicerrors.ErrInvalidQueuePriority),
		errors.Is(err, publicerrors.ErrInvalidKioskCredential):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, publicerrors.ErrPatientNotFound),
		errors.Is(err, publicerrors.ErrQueueEntryNotFound),
		errors.Is(err, publicerrors.ErrKioskCredentialNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, publicerrors.ErrPatientAlreadyExists),
		errors.Is(err, publicerrors.ErrDuplicatePatientEmail),
		errors.Is(err, publicerrors.ErrQueueEntryAlreadyExists),
		errors.Is(err, publicerrors.ErrDuplicateActiveTicket),
		errors.Is(err, publicerrors.ErrPatientUnavailable),
		errors.Is(err, publicerrors.ErrQueueEntryNotWaiting),
		errors.Is(err, publicerrors.ErrQueueEntryTerminal),
		errors.Is(err, publicerrors.ErrQueueEntryNotCalled),
		errors.Is(err, publicerrors.ErrKioskCredentialAlreadyExists):
		status, code = http.StatusConflict, "conflict"
	default:
		return nil
	}
	return &ogen.ErrorResponseStatusCode{
		StatusCode: status,
		Response:   ogen.ErrorResponse{Code: code, Message: err.Error()},
	}
}

func ErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "internal error"
	switch {
	case errors.Is(err, shared.ErrUnauthorized), errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
		status, code, message = http.StatusUnauthorized, "unauthorized", "authentication required"
	case errors.Is(err, shared.ErrForbidden):
		status, code, message = http.StatusForbidden, "forbidden", "operation not permitted"
	default:
		var decodeReq *ogenerrors.DecodeRequestError
		var decodeParams *ogenerrors.DecodeParamsError
		if errors.As(err, &decodeReq) || errors.As(err, &decodeParams) {
			status, code, message = http.StatusBadRequest, "invalid_request", "invalid request"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ogen.ErrorResponse{Code: code, Message: message})
}
