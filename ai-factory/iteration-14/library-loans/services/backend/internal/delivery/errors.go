package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

func clampInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func errDetail(code, message string) openapi.ErrorDetail {
	return openapi.ErrorDetail{Code: code, Message: message}
}

func errResponse(code, message string) openapi.ErrorResponse {
	return openapi.ErrorResponse{Error: errDetail(code, message)}
}

// uniformErrorHandler maps ogen decode/security/validation/internal errors to non-disclosing JSON responses,
// keeping 401 (unauthenticated) and 403 (forbidden) strictly distinct.
func uniformErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	msg := "internal server error"

	switch {
	case errors.Is(err, ErrUnauthenticated):
		status = http.StatusUnauthorized
		code = "unauthenticated"
		msg = "authentication required"
	case errors.Is(err, ErrForbidden):
		status = http.StatusForbidden
		code = "forbidden"
		msg = "insufficient permissions"
	case errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
		status = http.StatusUnauthorized
		code = "unauthenticated"
		msg = "authentication required"
	default:
		var decodeBodyErr *ogenerrors.DecodeBodyError
		var decodeParamErr *ogenerrors.DecodeParamError
		var decodeParamsErr *ogenerrors.DecodeParamsError
		var decodeReqErr *ogenerrors.DecodeRequestError
		if errors.As(err, &decodeBodyErr) || errors.As(err, &decodeParamErr) || errors.As(err, &decodeParamsErr) || errors.As(err, &decodeReqErr) {
			status = http.StatusBadRequest
			code = "invalid_request"
			msg = "invalid request"
		}
	}

	if status == http.StatusInternalServerError && err != nil {
		slog.Error("http handler internal error", "error", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errResponse(code, msg))
}
