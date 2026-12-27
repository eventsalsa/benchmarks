package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
)

func opaqueErr(code, msg string) oas.ErrorResponse {
	return oas.ErrorResponse{Code: code, Message: msg}
}

// NewError maps errors returned by handlers (or ogen security/decode hooks when a default
// response is defined) to uniform opaque HTTP responses, preserving 401/403/400 distinctly
// and mapping unrecognized/infrastructure errors to 500 Internal Server Error.
func (h *Handler) NewError(_ context.Context, err error) *oas.InternalErrorStatusCode {
	status, body := classifyHTTPError(err)
	if status == http.StatusInternalServerError {
		slog.Error("request failed with internal error", "error_type", errorType(err))
	}
	return &oas.InternalErrorStatusCode{
		StatusCode: status,
		Response:   body,
	}
}

func errorType(err error) string {
	if err == nil {
		return "none"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline_exceeded"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	return "internal"
}

// ErrorHandler writes uniform, non-disclosing JSON error bodies for ogen security,
// request-decode, and validation failures — preserving 401 vs 403 distinctly and
// mapping unrecognized errors to 500 Internal Server Error.
func ErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	w.Header().Set("Content-Type", "application/json")
	status, body := classifyHTTPError(err)
	if status == http.StatusInternalServerError {
		slog.Error("http edge error", "error_type", errorType(err))
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func classifyHTTPError(err error) (int, oas.ErrorResponse) {
	if errors.Is(err, ErrUnauthenticated) || errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
		return http.StatusUnauthorized, opaqueErr("unauthenticated", "authentication required")
	}
	if errors.Is(err, ErrForbidden) {
		return http.StatusForbidden, opaqueErr("forbidden", "insufficient permissions")
	}
	var decodeErr *ogenerrors.DecodeParamsError
	var decodeBodyErr *ogenerrors.DecodeBodyError
	var decodeReqErr *ogenerrors.DecodeRequestError
	if errors.As(err, &decodeErr) || errors.As(err, &decodeBodyErr) || errors.As(err, &decodeReqErr) {
		return http.StatusBadRequest, opaqueErr("bad_request", "invalid request")
	}
	var secErr *ogenerrors.SecurityError
	if errors.As(err, &secErr) {
		inner := secErr.Unwrap()
		if errors.Is(inner, ErrForbidden) {
			return http.StatusForbidden, opaqueErr("forbidden", "insufficient permissions")
		}
		return http.StatusUnauthorized, opaqueErr("unauthenticated", "authentication required")
	}
	return http.StatusInternalServerError, opaqueErr("internal_error", "internal error")
}

// NewHTTPHandler constructs the ogen HTTP handler mounted behind standard /healthz and /readyz checks.
func NewHTTPHandler(h *Handler, sec *SecurityHandler) (http.Handler, error) {
	return oas.NewServer(h, sec, oas.WithErrorHandler(ErrorHandler))
}
