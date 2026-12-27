package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func opaqueErr(code, message string) oas.ErrorResponse {
	return oas.ErrorResponse{
		Error: oas.ErrorDetail{
			Code:    code,
			Message: message,
		},
	}
}

func writeOpaqueJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(opaqueErr(code, message))
}

// NewErrorHandler returns an ogen ErrorHandler emitting uniform opaque error payloads.
func NewErrorHandler(logger *slog.Logger) ogenerrors.ErrorHandler {
	return func(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
		var secErr *ogenerrors.SecurityError
		if errors.As(err, &secErr) {
			if errors.Is(secErr.Err, ErrForbidden) {
				writeOpaqueJSONError(w, http.StatusForbidden, "forbidden", "access denied")
				return
			}
			writeOpaqueJSONError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if errors.Is(err, ErrForbidden) {
			writeOpaqueJSONError(w, http.StatusForbidden, "forbidden", "access denied")
			return
		}
		if errors.Is(err, ErrUnauthenticated) || errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
			writeOpaqueJSONError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		var decodeErr *ogenerrors.DecodeParamsError
		var decodeBodyErr *ogenerrors.DecodeBodyError
		var decodeRequestErr *ogenerrors.DecodeRequestError
		if errors.As(err, &decodeErr) || errors.As(err, &decodeBodyErr) || errors.As(err, &decodeRequestErr) {
			writeOpaqueJSONError(w, http.StatusBadRequest, "bad_request", "invalid request")
			return
		}
		if logger != nil {
			logger.Error("unhandled http error", "error", err)
		}
		writeOpaqueJSONError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}

func errBadRequest() oas.ErrorResponse {
	return opaqueErr("bad_request", "invalid request")
}

func errUnauthorized() oas.ErrorResponse {
	return opaqueErr("unauthorized", "authentication required")
}

func errForbidden() oas.ErrorResponse {
	return opaqueErr("forbidden", "access denied")
}

func errNotFound() oas.ErrorResponse {
	return opaqueErr("not_found", "resource not found")
}

func errConflict() oas.ErrorResponse {
	return opaqueErr("conflict", "operation conflicts with current state")
}

func errUnprocessable() oas.ErrorResponse {
	return opaqueErr("unprocessable_entity", "request could not be processed")
}
