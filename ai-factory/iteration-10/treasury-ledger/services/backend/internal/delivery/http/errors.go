package httpdelivery

import (
	"context"
	"errors"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/ogen-go/ogen/validate"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http/openapi"
)

func errorResponse(code, msg string) openapi.ErrorResponse {
	return openapi.ErrorResponse{
		Code:    code,
		Message: msg,
	}
}

// NewError maps ogen security and decode/validation errors into uniform, non-disclosing responses
// while keeping 401, 403, and 400 strictly distinct.
func (h *Handler) NewError(_ context.Context, err error) *openapi.ErrorResponseStatusCode {
	var secErr *ogenerrors.SecurityError
	if errors.As(err, &secErr) {
		if errors.Is(secErr, ErrForbidden) {
			return &openapi.ErrorResponseStatusCode{
				StatusCode: http.StatusForbidden,
				Response:   errorResponse("forbidden", "access denied"),
			}
		}
		return &openapi.ErrorResponseStatusCode{
			StatusCode: http.StatusUnauthorized,
			Response:   errorResponse("unauthorized", "authentication required"),
		}
	}
	if errors.Is(err, ErrForbidden) {
		return &openapi.ErrorResponseStatusCode{
			StatusCode: http.StatusForbidden,
			Response:   errorResponse("forbidden", "access denied"),
		}
	}
	if errors.Is(err, ErrUnauthenticated) {
		return &openapi.ErrorResponseStatusCode{
			StatusCode: http.StatusUnauthorized,
			Response:   errorResponse("unauthorized", "authentication required"),
		}
	}

	var (
		decodeParamsErr  *ogenerrors.DecodeParamsError
		decodeParamErr   *ogenerrors.DecodeParamError
		decodeRequestErr *ogenerrors.DecodeRequestError
		decodeBodyErr    *ogenerrors.DecodeBodyError
		validateErr      *validate.Error
	)
	if errors.As(err, &decodeParamsErr) ||
		errors.As(err, &decodeParamErr) ||
		errors.As(err, &decodeRequestErr) ||
		errors.As(err, &decodeBodyErr) ||
		errors.As(err, &validateErr) {
		return &openapi.ErrorResponseStatusCode{
			StatusCode: http.StatusBadRequest,
			Response:   errorResponse("invalid_request", "invalid request"),
		}
	}

	return &openapi.ErrorResponseStatusCode{
		StatusCode: http.StatusInternalServerError,
		Response:   errorResponse("internal_error", "internal server error"),
	}
}
