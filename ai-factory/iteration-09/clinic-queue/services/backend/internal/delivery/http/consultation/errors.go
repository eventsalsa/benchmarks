package consultation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	publicerrors "clinicqueue.dev/backend/internal/component/consultation/public/errors"
	ogen "clinicqueue.dev/backend/internal/delivery/http/consultation/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

func mapError(err error) *ogen.ErrorResponseStatusCode {
	status, code := 0, ""
	switch {
	case errors.Is(err, publicerrors.ErrInvalidConsultationPatient),
		errors.Is(err, publicerrors.ErrInvalidConsultation),
		errors.Is(err, publicerrors.ErrInvalidFollowUp):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, publicerrors.ErrConsultationPatientNotFound),
		errors.Is(err, publicerrors.ErrConsultationNotFound),
		errors.Is(err, publicerrors.ErrFollowUpNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, publicerrors.ErrConsultationPatientErased):
		status, code = http.StatusGone, "gone"
	case errors.Is(err, publicerrors.ErrConsultationAlreadyExists),
		errors.Is(err, publicerrors.ErrFollowUpAlreadyExists):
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
