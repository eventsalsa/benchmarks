package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"github.com/ogen-go/ogen/ogenerrors"

	conspub "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	recpub "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/oas"
)

func errorResponse(status int, message string) *oas.ErrorResponseStatusCode {
	return &oas.ErrorResponseStatusCode{
		StatusCode: status,
		Response: oas.ErrorResponse{
			Error: message,
		},
	}
}

// mapError translates public BC boundary errors and ogen security errors into
// uniform, non-disclosing HTTP responses.
func (h *Handler) mapError(err error) *oas.ErrorResponseStatusCode {
	if err == nil {
		return nil
	}
	var secErr *ogenerrors.SecurityError
	if errors.As(err, &secErr) {
		if errors.Is(secErr.Err, errForbidden) {
			return errorResponse(http.StatusForbidden, "forbidden")
		}
		return errorResponse(http.StatusUnauthorized, "unauthorized")
	}
	var (
		decReqErr    *ogenerrors.DecodeRequestError
		decBodyErr   *ogenerrors.DecodeBodyError
		decParamsErr *ogenerrors.DecodeParamsError
		decParamErr  *ogenerrors.DecodeParamError
	)
	if errors.As(err, &decReqErr) ||
		errors.As(err, &decBodyErr) ||
		errors.As(err, &decParamsErr) ||
		errors.As(err, &decParamErr) {
		return errorResponse(http.StatusBadRequest, "invalid request")
	}
	switch {
	case errors.Is(err, errForbidden):
		return errorResponse(http.StatusForbidden, "forbidden")
	case errors.Is(err, errUnauthenticated), errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
		return errorResponse(http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, recpub.ErrInvalidInput), errors.Is(err, conspub.ErrInvalidInput):
		return errorResponse(http.StatusBadRequest, "invalid request")
	case errors.Is(err, recpub.ErrNotFound), errors.Is(err, conspub.ErrNotFound):
		return errorResponse(http.StatusNotFound, "resource not found")
	case errors.Is(err, recpub.ErrErased), errors.Is(err, conspub.ErrErased):
		return errorResponse(http.StatusGone, "patient data erased")
	case errors.Is(err, recpub.ErrUnauthorized):
		return errorResponse(http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, recpub.ErrConflict), errors.Is(err, conspub.ErrConflict):
		return errorResponse(http.StatusConflict, "conflict")
	case command.IsRejected(err):
		return errorResponse(http.StatusConflict, "request rejected")
	default:
		h.logger.Error("unhandled request error", "error_class", "internal")
		return errorResponse(http.StatusInternalServerError, "internal error")
	}
}

// NewError implements oas.Handler.NewError.
func (h *Handler) NewError(_ context.Context, err error) *oas.ErrorResponseStatusCode {
	return h.mapError(err)
}

// HTTPErrorHandler maps ogen transport/security errors to uniform, non-disclosing JSON responses.
func HTTPErrorHandler(logger *slog.Logger) func(ctx context.Context, w http.ResponseWriter, r *http.Request, err error) {
	return func(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
		status := http.StatusBadRequest
		msg := "invalid request"

		var secErr *ogenerrors.SecurityError
		if errors.As(err, &secErr) {
			if errors.Is(secErr.Err, errForbidden) {
				status = http.StatusForbidden
				msg = "forbidden"
			} else {
				status = http.StatusUnauthorized
				msg = "unauthorized"
			}
		} else if errors.Is(err, errForbidden) {
			status = http.StatusForbidden
			msg = "forbidden"
		} else if errors.Is(err, errUnauthenticated) {
			status = http.StatusUnauthorized
			msg = "unauthorized"
		} else if errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
			status = http.StatusUnauthorized
			msg = "unauthorized"
		} else if logger != nil {
			logger.Warn("request decode rejected", "error_class", "transport")
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
}
