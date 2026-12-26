package rest

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	consultationPublic "github.com/clinic-queue/backend/internal/component/consultation/public"
	receptionPublic "github.com/clinic-queue/backend/internal/component/reception/public"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

func writeJSONError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(gen.ErrorResponse{
		Code:    code,
		Message: msg,
	})
}

func isDecodeError(err error) bool {
	var bodyErr *ogenerrors.DecodeBodyError
	var paramErr *ogenerrors.DecodeParamError
	var paramsErr *ogenerrors.DecodeParamsError
	var reqErr *ogenerrors.DecodeRequestError
	var ogenErr ogenerrors.Error
	return errors.As(err, &bodyErr) ||
		errors.As(err, &paramErr) ||
		errors.As(err, &paramsErr) ||
		errors.As(err, &reqErr) ||
		errors.As(err, &ogenErr)
}

func mapError(err error) *gen.ErrorResponseStatusCode {
	var secErr *ogenerrors.SecurityError
	if errors.As(err, &secErr) {
		if errors.Is(secErr.Err, errForbidden) {
			return &gen.ErrorResponseStatusCode{
				StatusCode: http.StatusForbidden,
				Response:   gen.ErrorResponse{Code: "forbidden", Message: "access denied"},
			}
		}
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusUnauthorized,
			Response:   gen.ErrorResponse{Code: "unauthorized", Message: "authentication required"},
		}
	}
	if isDecodeError(err) {
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusBadRequest,
			Response:   gen.ErrorResponse{Code: "bad_request", Message: "invalid request"},
		}
	}
	switch {
	case errors.Is(err, errForbidden):
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusForbidden,
			Response:   gen.ErrorResponse{Code: "forbidden", Message: "access denied"},
		}
	case errors.Is(err, errUnauthorized):
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusUnauthorized,
			Response:   gen.ErrorResponse{Code: "unauthorized", Message: "authentication required"},
		}
	case errors.Is(err, receptionPublic.ErrPatientNotFound),
		errors.Is(err, receptionPublic.ErrEntryNotFound),
		errors.Is(err, receptionPublic.ErrCredentialNotFound),
		errors.Is(err, receptionPublic.ErrFollowUpNotFound),
		errors.Is(err, consultationPublic.ErrConsultationNotFound):
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusNotFound,
			Response:   gen.ErrorResponse{Code: "not_found", Message: "resource not found"},
		}
	case errors.Is(err, receptionPublic.ErrPatientAlreadyExists),
		errors.Is(err, receptionPublic.ErrDuplicateEmail),
		errors.Is(err, receptionPublic.ErrEntryAlreadyCheckedIn),
		errors.Is(err, receptionPublic.ErrInvalidStateTransition),
		errors.Is(err, receptionPublic.ErrCredentialExists),
		errors.Is(err, receptionPublic.ErrCredentialRevoked),
		errors.Is(err, receptionPublic.ErrFollowUpExists),
		errors.Is(err, consultationPublic.ErrConsultationExists),
		errors.Is(err, consultationPublic.ErrAlreadyRecorded):
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusConflict,
			Response:   gen.ErrorResponse{Code: "conflict", Message: "resource state conflict"},
		}
	case errors.Is(err, receptionPublic.ErrPatientErased),
		errors.Is(err, consultationPublic.ErrPatientErased):
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusGone,
			Response:   gen.ErrorResponse{Code: "erased", Message: "patient data erased"},
		}
	case errors.Is(err, receptionPublic.ErrInvalidPatientDetails),
		errors.Is(err, receptionPublic.ErrInvalidQueueEntry),
		errors.Is(err, receptionPublic.ErrInvalidRoom),
		errors.Is(err, receptionPublic.ErrInvalidKioskLabel),
		errors.Is(err, receptionPublic.ErrInvalidCredential),
		errors.Is(err, receptionPublic.ErrInvalidFollowUp),
		errors.Is(err, consultationPublic.ErrInvalidConsultation),
		errors.Is(err, consultationPublic.ErrInvalidNotes):
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusUnprocessableEntity,
			Response:   gen.ErrorResponse{Code: "validation_error", Message: "validation failed"},
		}
	default:
		slog.Error("unhandled REST error", "err", err)
		return &gen.ErrorResponseStatusCode{
			StatusCode: http.StatusInternalServerError,
			Response:   gen.ErrorResponse{Code: "internal_error", Message: "internal server error"},
		}
	}
}
